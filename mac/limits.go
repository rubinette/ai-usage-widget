package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	Source     string  `json:"source"`      // "cli"
	At         string  `json:"at"`
}

// planLimits reads the 5-hour and weekly limits with Claude Code's own /usage command. Claude Code handles its
// sign-in (and refreshes it) itself; this program never touches the credentials. --no-session-persistence keeps it
// from leaving a transcript every run.
func planLimits(e env) []limit {
	claude := findCLI(e.home, "claude")
	if claude == "" {
		fmt.Fprintln(os.Stderr, "plan_limits: claude CLI not found")
		return []limit{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd, err := cliCommand(ctx, e.home, claude, "-p", "/usage", "--no-session-persistence")
	if err != nil {
		fmt.Fprintln(os.Stderr, "plan_limits:", err)
		return []limit{}
	}
	defer os.RemoveAll(cmd.Dir)
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && (ctx.Err() != nil || !errors.As(err, &exit)) {
		fmt.Fprintln(os.Stderr, "plan_limits:", err)
		return []limit{}
	}
	limits := parseUsage(string(out), e.now)
	if len(limits) == 0 {
		fmt.Fprintf(os.Stderr, "plan_limits: no limits in /usage output (exit %d)\n", cmd.ProcessState.ExitCode())
		return []limit{}
	}
	return limits
}

// cliDirs returns common user and Homebrew CLI bin directories omitted by launchd's bare PATH.
func cliDirs(home string) []string {
	return []string{
		filepath.Join(home, ".local/bin"),
		filepath.Join(home, ".local/share/fnm/aliases/default/bin"),
		filepath.Join(home, "Library/Application Support/fnm/aliases/default/bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
	}
}

// findCLI returns the first existing <dir>/<name> across cliDirs(home), or <name> on PATH, or "".
func findCLI(home, name string) string {
	for _, dir := range cliDirs(home) {
		c := filepath.Join(dir, name)
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	if onPath, err := exec.LookPath(name); err == nil {
		return onPath
	}
	return ""
}

// ws is what Python's \s matches: ASCII and Unicode white space, including the narrow no-break space the CLI prints.
const ws = `[\t-\r\x{1c}-\x{1f}\x{85}\p{Z}]`

// Newer CLIs print the window's progress before the reset ("3% used · 1h 35m of 5h · resets ..."). That segment is
// lazy (??) so it never swallows "· resets ..." when nothing sits in between.
var (
	usageLineRe = regexp.MustCompile(`^` + ws + `*Current (session|week \(([^)]+)\)): (\d+)% used(?: · .*?)??(?: · resets (.+?)(?: \(([^)]+)\))?)?` + ws + `*$`)
	ampmSpaceRe = regexp.MustCompile(`\s+(am|pm)\b`)
)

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
			x.Resets = resetTime(m[4], m[5], now)
		}
		limits = append(limits, x)
	}
	return limits
}

func resetTime(text, tz string, now time.Time) *string {
	loc := time.Local
	if tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			loc = loaded
		}
	}
	text = strings.ToLower(strings.TrimSpace(text))
	text = strings.ReplaceAll(text, "\u202f", "")
	text = strings.ReplaceAll(text, "\u00a0", " ")
	text = ampmSpaceRe.ReplaceAllString(text, "$1")
	nowInLoc := now.In(loc)
	for _, f := range resetLayouts {
		t, err := time.ParseInLocation(f.layout, fmt.Sprintf("%d %s", nowInLoc.Year(), text), loc)
		if err != nil {
			continue
		}
		if f.dated {
			if int(t.Month()) < int(nowInLoc.Month())-6 { // December printing a January date
				t = time.Date(nowInLoc.Year()+1, t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, loc)
			} else if int(t.Month()) > int(nowInLoc.Month())+6 { // January printing a just-expired December date
				t = time.Date(nowInLoc.Year()-1, t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, loc)
			}
		} else {
			y, mo, d := nowInLoc.Date()
			h, mi := t.Hour(), t.Minute()
			if t = time.Date(y, mo, d, h, mi, 0, 0, loc); t.Before(nowInLoc.Truncate(time.Microsecond)) {
				t = time.Date(y, mo, d+1, h, mi, 0, 0, loc) // already past today: tomorrow's
			}
		}
		return ptr(t.In(time.Local).Format(minuteLayout))
	}
	return nil
}
