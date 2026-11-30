package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// limit is one plan limit: the 5-hour window or a weekly one.
type limit struct {
	Label      string  `json:"label"`
	Percent    int     `json:"percent"`
	Resets     *string `json:"resets"`      // local time, to the minute
	ResetsText *string `json:"resets_text"` // as the CLI printed it
	Source     string  `json:"source"`      // "cli" or "desktop"
	At         string  `json:"at"`
}

// planLimits reads the 5-hour and weekly limits with Claude Code's own /usage command. Claude Code handles its
// sign-in (and refreshes it) itself; this program never touches the credentials. --no-session-persistence keeps it
// from leaving a transcript every run.
func planLimits(e env) []limit {
	claude := findCLI(e.home, "claude")
	if claude == "" {
		fmt.Fprintln(os.Stderr, "plan_limits: claude CLI not found, using Claude Desktop's last sample")
		return desktopLimits(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, claude, "-p", "/usage", "--no-session-persistence")
	cmd.Dir = filepath.Join(e.home, ".claude/token-usage")
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && (ctx.Err() != nil || !errors.As(err, &exit)) {
		fmt.Fprintln(os.Stderr, "plan_limits:", err)
		return []limit{}
	}
	limits := parseUsage(string(out), e.now)
	if len(limits) == 0 {
		fmt.Fprintf(os.Stderr, "plan_limits: no limits in /usage output (exit %d), using Claude Desktop's last sample\n",
			cmd.ProcessState.ExitCode())
		return desktopLimits(e)
	}
	return limits
}

// findCLI returns the first of $HOME/.local/bin/<name>, the extra paths, /opt/homebrew/bin/<name>,
// /usr/local/bin/<name> and <name> on PATH that exists, or "". launchd starts the export with a bare PATH, hence the
// usual install places. The extra paths come before Homebrew's because a Homebrew or npm install can be a script for
// an interpreter that launchd's PATH lacks (npm's codex needs node).
func findCLI(home, name string, extra ...string) string {
	onPath, _ := exec.LookPath(name)
	for _, c := range slices.Concat([]string{filepath.Join(home, ".local/bin", name)}, extra,
		[]string{"/opt/homebrew/bin/" + name, "/usr/local/bin/" + name, onPath}) {
		if _, err := os.Stat(c); c != "" && err == nil {
			return c
		}
	}
	return ""
}

// ws is what Python's \s matches: ASCII and Unicode white space, including the narrow no-break space the CLI prints.
const ws = `[\t-\r\x{1c}-\x{1f}\x{85}\p{Z}]`

var usageLineRe = regexp.MustCompile(`^` + ws + `*Current (session|week \(([^)]+)\)): (\d+)% used(?: · resets (.+?)(?: \(([^)]+)\))?)?` + ws + `*$`)

// Reset times as the CLI prints them, in the Mac's local time: "Dec 5 at 11:59pm", "Dec 5 at 3pm", "2:39am", "3pm".
var resetLayouts = []struct {
	layout string
	dated  bool
}{{"2006 Jan 2 at 3:04pm", true}, {"2006 Jan 2 at 3pm", true}, {"2006 3:04pm", false}, {"2006 3pm", false}}

func parseUsage(out string, now time.Time) []limit {
	limits := []limit{}
	for _, line := range strings.Split(out, "\n") {
		m := usageLineRe.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
		if m == nil {
			continue
		}
		x := limit{Label: "5 小時", Source: "cli", At: now.Format(minuteLayout)}
		x.Percent, _ = strconv.Atoi(m[3])
		if m[1] != "session" {
			x.Label = "每週"
			if m[2] != "all models" {
				x.Label = "每週 " + m[2]
			}
		}
		if m[4] != "" {
			x.ResetsText = ptr(m[4])
			x.Resets = resetTime(m[4], now)
		}
		limits = append(limits, x)
	}
	return limits
}

func resetTime(text string, now time.Time) *string {
	text = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(text), " ", " "))
	for _, f := range resetLayouts {
		t, err := time.ParseInLocation(f.layout, fmt.Sprintf("%d %s", now.Year(), text), time.Local)
		if err != nil {
			continue
		}
		if f.dated {
			if int(t.Month()) < int(now.Month())-6 { // December printing a January date
				t = time.Date(now.Year()+1, t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, time.Local)
			}
		} else {
			y, mo, d := now.Date()
			h, mi := t.Hour(), t.Minute()
			if t = time.Date(y, mo, d, h, mi, 0, 0, time.Local); t.Before(now.Truncate(time.Microsecond)) {
				t = time.Date(y, mo, d+1, h, mi, 0, 0, time.Local) // already past today: tomorrow's
			}
		}
		return ptr(t.Format(minuteLayout))
	}
	return nil
}

// desktopLimits is the fallback: the last plan-usage sample Claude Desktop saved (only when its usage card was shown).
func desktopLimits(e env) []limit {
	b, err := os.ReadFile(filepath.Join(e.home, "Library/Application Support/Claude/plan-usage-history.json"))
	var h struct {
		Samples []struct {
			T float64            `json:"t"`
			U map[string]float64 `json:"u"`
		} `json:"samples"`
	}
	if err != nil || !decode(b, &h) || len(h.Samples) == 0 {
		return []limit{}
	}
	last := h.Samples[len(h.Samples)-1]
	at := time.UnixMicro(int64(last.T * 1000)).In(time.Local).Format(minuteLayout)
	out := []limit{}
	for _, k := range []struct{ key, label string }{{"fh", "5 小時"}, {"sd", "每週"}} {
		if v, ok := last.U[k.key]; ok {
			out = append(out, limit{Label: k.label, Percent: int(v), Source: "desktop", At: at})
		}
	}
	return out
}
