// Command claude-usage-widget is the Mac side of the Claude usage widget.
//
//	claude-usage-widget export        launchd, every 5 minutes: usage-daily.csv and the widget's claude-usage.json
//	claude-usage-widget heartbeat     launchd, every minute: heartbeat.json
//	claude-usage-widget check FILE    doctor.sh: report on a claude-usage.json
//
// Its state (the usage-daily.csv ledger, the price cache, heartbeat.json and a copy of the widget script) lives next
// to the executable, which install.sh puts in ~/.claude/token-usage.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const usageText = `usage: claude-usage-widget export | heartbeat | check FILE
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
	case "heartbeat":
		var home, state string
		if home, state, err = dirs(); err == nil {
			err = heartbeat(home, state, time.Now())
		}
	case "check":
		if len(os.Args) != 3 {
			fmt.Fprint(os.Stderr, usageText)
			os.Exit(2)
		}
		os.Exit(check(os.Args[2], time.Now()))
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
	home        string // transcripts in .claude/projects; Claude Desktop's files in Library/Application Support/Claude
	state       string // the ledger, the price cache, heartbeat.json and the widget script copy
	widget      string // Scriptable's iCloud folder: claude-usage.json and the page scripts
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
		widget:      filepath.Join(home, "Library/Mobile Documents/iCloud~dk~simonbs~Scriptable/Documents"),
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
	if v, ok := os.LookupEnv("USAGE_WIDGET_DIR"); ok {
		if v == "~" || strings.HasPrefix(v, "~/") {
			v = home + v[1:]
		}
		e.widget = v
	}
	return e, nil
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
