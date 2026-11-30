package main

// Other AI tools' plan limits, read the way planLimits reads Claude's: with each tool's own CLI, which handles its
// sign-in itself. This program never touches their credentials.

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// otherPlan is one quota pool of another tool's subscription: ChatGPT's, or one of Antigravity's model groups.
type otherPlan struct {
	Name   string  `json:"name"`   // "ChatGPT" or "Antigravity"
	Models *string `json:"models"` // the model group the pool is for ("Gemini", "Claude/GPT"); null for the whole plan
	Plan   *string `json:"plan"`   // as the tool names it ("plus")
	Limits []limit `json:"limits"` // "5 小時" first, then "每週"; empty when the CLI was found but failed
}

// The ChatGPT desktop app bundles a native Codex CLI, which runs without anything on PATH.
const chatGPTCodex = "/Applications/ChatGPT.app/Contents/Resources/codex-cli/bin/codex"

const cliTimeout = 30 * time.Second

// otherPlans reads ChatGPT's limits through Codex and Antigravity's through agy. A tool whose CLI is not on this Mac
// is left out; one whose CLI fails gets an entry with no limits, so the widget can say it could not read them.
func otherPlans(e env) []otherPlan {
	plans := []otherPlan{}
	for _, t := range []struct {
		name, cli string
		read      func(cli string, now time.Time) ([]otherPlan, error)
	}{
		{"ChatGPT", findCLI(e.home, "codex", chatGPTCodex), codexLimits},
		{"Antigravity", findCLI(e.home, "agy"), agyLimits},
	} {
		if t.cli == "" {
			continue
		}
		got, err := t.read(t.cli, e.now)
		if err != nil {
			fmt.Fprintf(os.Stderr, "other_plans: %s (%s): %v\n", t.name, t.cli, err)
			got = []otherPlan{{Name: t.name, Limits: []limit{}}}
		}
		plans = append(plans, got...)
	}
	return plans
}

// cliCommand prepares a run of another tool's CLI: in a new empty working directory (agy treats its working directory
// as a workspace), which the caller removes, with Homebrew's prefixes on PATH for a CLI that is a node script, and in
// a process group of its own, so that stopping it also stops what it started (npm's codex runs the real one as a
// child).
func cliCommand(ctx context.Context, cli string, args ...string) (*exec.Cmd, error) {
	dir, err := os.MkdirTemp("", "claude-usage-widget-")
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH=/opt/homebrew/bin:/usr/local/bin:"+os.Getenv("PATH"))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return cmd, nil
}

// The JSON-RPC requests to `codex app-server`, one per line: initialize, then the account's rate limits (id 2).
const codexRequests = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"claude-usage-widget","version":"1"}}}
{"jsonrpc":"2.0","method":"initialized"}
{"jsonrpc":"2.0","id":2,"method":"account/rateLimits/read"}
`

// codexLimits asks `codex app-server` for the ChatGPT plan's rate limits. The server answers in about a second, but
// only while its input is open (it exits at end of input without answering), so it is stopped after the reply.
func codexLimits(codex string, now time.Time) ([]otherPlan, error) {
	ctx, cancel := context.WithTimeout(context.Background(), cliTimeout)
	defer cancel()
	cmd, err := cliCommand(ctx, codex, "app-server")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(cmd.Dir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	io.WriteString(stdin, codexRequests) // a server that is gone shows up below as no reply
	var reply []byte
	sc := bufio.NewScanner(stdout)
	sc.Buffer(nil, 1<<22)
	for reply == nil && sc.Scan() {
		var m struct {
			ID json.RawMessage `json:"id"`
		}
		if json.Unmarshal(sc.Bytes(), &m) == nil && string(m.ID) == "2" {
			reply = bytes.Clone(sc.Bytes())
		}
	}
	cmd.Cancel()
	waitErr := cmd.Wait()
	switch {
	case reply != nil:
		p, err := parseCodexLimits(reply, now)
		if err != nil {
			return nil, err
		}
		return []otherPlan{p}, nil
	case ctx.Err() != nil:
		return nil, fmt.Errorf("no reply in %v", cliTimeout)
	}
	return nil, fmt.Errorf("exited without replying (%v)", waitErr)
}

// parseCodexLimits reads app-server's reply to account/rateLimits/read. rateLimits.primary and .secondary are the
// plan's windows, either of them null: usedPercent is the share used, resetsAt Unix seconds.
func parseCodexLimits(line []byte, now time.Time) (otherPlan, error) {
	type window struct {
		UsedPercent        float64 `json:"usedPercent"`
		WindowDurationMins float64 `json:"windowDurationMins"`
		ResetsAt           float64 `json:"resetsAt"`
	}
	var r struct {
		Result *struct {
			RateLimits *struct {
				Primary   *window `json:"primary"`
				Secondary *window `json:"secondary"`
				PlanType  *string `json:"planType"`
			} `json:"rateLimits"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(line, &r); err != nil {
		return otherPlan{}, err
	}
	if r.Error != nil {
		return otherPlan{}, fmt.Errorf("error reply: %s", r.Error.Message)
	}
	if r.Result == nil || r.Result.RateLimits == nil {
		return otherPlan{}, errors.New("no rateLimits in the reply")
	}
	rl := r.Result.RateLimits
	p := otherPlan{Name: "ChatGPT", Plan: rl.PlanType}
	for _, w := range []*window{rl.Primary, rl.Secondary} {
		if w == nil || w.WindowDurationMins <= 0 {
			continue
		}
		p.Limits = append(p.Limits, otherLimit(codexWindow(int(w.WindowDurationMins)), int(math.Round(w.UsedPercent)),
			time.Unix(int64(w.ResetsAt), 0), now))
	}
	if len(p.Limits) == 0 {
		return otherPlan{}, errors.New("no rate-limit windows in the reply")
	}
	sortWindows(p.Limits)
	return p, nil
}

func codexWindow(mins int) string {
	switch {
	case mins == 300:
		return "5 小時"
	case mins == 7*1440:
		return "每週"
	case mins%1440 == 0:
		return fmt.Sprintf("%d 天", mins/1440)
	}
	return strconv.FormatFloat(float64(mins)/60, 'f', -1, 64) + " 小時"
}

// agyLimits runs Antigravity's /usage command, which exits by itself in about 2.5 seconds and does not start a
// conversation. --log-file /dev/null stops it adding a log file to ~/.gemini/antigravity-cli/log every run.
func agyLimits(agy string, now time.Time) ([]otherPlan, error) {
	ctx, cancel := context.WithTimeout(context.Background(), cliTimeout)
	defer cancel()
	cmd, err := cliCommand(ctx, agy, "-p", "/usage", "--log-file", "/dev/null")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(cmd.Dir)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("no reply in %v", cliTimeout)
	}
	plans := parseAgyUsage(string(out), now)
	switch {
	case len(plans) > 0:
		return plans, nil
	case err != nil:
		return nil, err
	}
	return nil, errors.New("no limits in /usage output")
}

var (
	agyWindows = map[string]string{"Five Hour Limit Remaining": "5 小時", "Weekly Limit Remaining": "每週"}
	agyGroups  = map[string]string{"Gemini Models": "Gemini", "Claude and GPT models": "Claude/GPT"}
)

// parseAgyUsage reads `agy -p /usage`: one line per model group and window, tab separated, with the percentage LEFT
// and the reset time in UTC. It returns one plan per group, in the order agy prints them, and skips lines it cannot
// read.
func parseAgyUsage(out string, now time.Time) []otherPlan {
	var groups ordered[string, []limit]
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if len(f) < 4 || f[0] == "" || f[1] == "" {
			continue
		}
		num, isPct := strings.CutSuffix(f[2], "%")
		left, err := strconv.ParseFloat(num, 64)
		if !isPct || err != nil {
			continue
		}
		label, ok := agyWindows[f[1]]
		if !ok {
			label = strings.TrimSuffix(f[1], " Limit Remaining")
		}
		resets, _ := time.Parse(time.RFC3339, f[3]) // unreadable: the zero time, so no reset time
		g := groups.at(f[0])
		*g = append(*g, otherLimit(label, int(math.Round(100-left)), resets, now))
	}
	plans := []otherPlan{}
	for _, k := range groups.keys {
		models, ok := agyGroups[k]
		if !ok {
			models = strings.TrimSuffix(strings.TrimSuffix(k, " Models"), " models")
		}
		ls := *groups.m[k]
		sortWindows(ls)
		plans = append(plans, otherPlan{Name: "Antigravity", Models: ptr(models), Limits: ls})
	}
	return plans
}

// otherLimit is one window of another tool's plan. It has no reset time while nothing is used, because an unused
// window has none (agy prints 1970, or a rolling now + 5 hours), or when the time is before 2000.
func otherLimit(label string, used int, resets, now time.Time) limit {
	x := limit{Label: label, Percent: used, Source: "cli", At: now.Format(minuteLayout)}
	if used != 0 && resets.Year() >= 2000 {
		x.Resets = ptr(resets.In(time.Local).Format(minuteLayout))
	}
	return x
}

// sortWindows puts "5 小時" first, then "每週", then the other windows in the order the CLI printed them.
func sortWindows(ls []limit) {
	rank := func(x limit) int {
		if i := slices.Index([]string{"5 小時", "每週"}, x.Label); i >= 0 {
			return i
		}
		return 2
	}
	slices.SortStableFunc(ls, func(a, b limit) int { return cmp.Compare(rank(a), rank(b)) })
}
