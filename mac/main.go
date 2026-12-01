// Command ai-usage-widget is the Mac side of the AI usage widget (Claude Code, Codex, Antigravity).
//
//	ai-usage-widget export        launchd, every 5 minutes: ledgers and the widget's ai-usage.json
//	ai-usage-widget check FILE    doctor.sh: report on an ai-usage.json
//
// Its state (the ledgers, the price cache and a copy of the widget script) lives next
// to the executable, which install.sh puts in ~/.ai-usage-widget.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const usageText = `usage: ai-usage-widget export | check FILE | status [--compact] [--json] [-p PROVIDER] [-w [SEC]] [FILE]
`

const (
	dateLayout    = "2006-01-02"
	minuteLayout  = "2006-01-02T15:04-07:00"
	secondsLayout = "2006-01-02T15:04:05-07:00"
)

func main() {
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "export":
		var e env
		if e, err = exportEnv(); err == nil {
			err = export(e)
		}
	case "check":
		if len(os.Args) != 3 {
			fmt.Fprint(os.Stderr, usageText)
			os.Exit(2)
		}
		os.Exit(check(os.Args[2], time.Now()))
	case "status":
		os.Exit(runStatus(os.Args[2:], time.Now()))
	case "help", "-h", "--help":
		fmt.Print(usageText)
	default:
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// env is everything export takes from outside the transcripts, read once here.
type env struct {
	now         time.Time
	home        string // transcripts in .claude/projects and .gemini/antigravity-cli/brain
	state       string // the ledgers, the price cache and the widget script copy
	widget      string // Scriptable's iCloud folder: ai-usage.json and the page scripts
	days        int    // how far back the ledger is recounted from transcripts
	fetchPrices bool
	pageScripts bool
	skipPages   []string // pages that get no script of their own (their old copies are deleted)
}

func exportEnv() (env, error) {
	home, state, err := dirs()
	if err != nil {
		return env{}, err
	}
	e := env{now: time.Now(), home: home, state: state, days: 90,
		widget:      resolveWidgetDir(home),
		fetchPrices: os.Getenv("USAGE_WIDGET_PRICE_FETCH") != "0",
		pageScripts: os.Getenv("USAGE_WIDGET_PAGE_SCRIPTS") != "0"}
	if v := os.Getenv("USAGE_WIDGET_SKIP_PAGES"); v != "" {
		e.skipPages = strings.Split(v, ",")
	}
	if v := os.Getenv("USAGE_DAYS"); v != "" {
		if e.days, err = strconv.Atoi(v); err != nil {
			return env{}, fmt.Errorf("USAGE_DAYS: %w", err)
		}
	}
	return e, nil
}

func resolveWidgetDir(home string) string {
	if v, ok := os.LookupEnv("USAGE_WIDGET_DIR"); ok {
		if v == "~" || strings.HasPrefix(v, "~/") {
			return home + v[1:]
		}
		return v
	}
	return filepath.Join(home, "Library/Mobile Documents/iCloud~dk~simonbs~Scriptable/Documents")
}

// dirs returns $HOME and the directory holding the executable.
func dirs() (home, state string, err error) {
	if home, err = os.UserHomeDir(); err != nil {
		return "", "", err
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	return home, filepath.Dir(exe), err
}
