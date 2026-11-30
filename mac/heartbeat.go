package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	claudeApp  = "/Applications/Claude.app/Contents/MacOS/Claude"
	sessionBin = "/Library/Application Support/Claude/claude-code/"
)

// beat is heartbeat.json; export copies it into the widget data.
type beat struct {
	Beat              string      `json:"beat"`
	AppRunning        bool        `json:"app_running"`
	Reopened          bool        `json:"reopened"`
	SessionProcs      int         `json:"session_procs"`
	RCServe           *bool       `json:"rc_serve"` // null when Claude's Remote Control state cannot be read
	Online            bool        `json:"online"`
	KeepAwake         bool        `json:"keep_awake"`
	KeepAwakeExpected bool        `json:"keep_awake_expected"`
	OnAC              bool        `json:"on_ac"`
	Paused            bool        `json:"paused"`
	Beats             int         `json:"beats"`
	Since             string      `json:"since"`
	Events            [][2]string `json:"events"` // [time, what happened], the last 20
}

// heartbeat checks, once a minute under launchd, that the Mac is awake (a beat only runs when it is), that Claude
// Desktop is running (it is reopened in the background if not), that Remote Control is serving, and that the network
// reaches Anthropic. It never sends a message to a session, so it uses no tokens.
//
// Creating heartbeat.pause next to this program pauses the automatic reopen (for example when you quit Claude on
// purpose); deleting it resumes.
func heartbeat(home, state string, now time.Time) error {
	path := filepath.Join(state, "heartbeat.json")
	var prev struct {
		Beat    string      `json:"beat"`
		Online  *bool       `json:"online"`
		RCServe *bool       `json:"rc_serve"`
		Beats   int         `json:"beats"`
		Since   string      `json:"since"`
		Events  [][2]string `json:"events"`
	}
	if b, err := os.ReadFile(path); err == nil {
		decode(b, &prev)
	}
	stamp := now.Format(secondsLayout)
	events := prev.Events
	event := func(text string) { events = append(events, [2]string{stamp, text}) }

	ps, _ := exec.Command("ps", "-axo", "comm=").Output()
	procs := strings.Split(string(ps), "\n")
	appRunning := slices.Contains(procs, claudeApp)
	sessionProcs := 0
	for _, p := range procs {
		if strings.Contains(p, sessionBin) {
			sessionProcs++
		}
	}

	// A gap well over the 60 s interval means the Mac slept (launchd does not run jobs while it is asleep).
	if last, err := time.Parse(time.RFC3339, prev.Beat); err == nil {
		if gap := now.Sub(last).Seconds(); gap > 180 {
			event(fmt.Sprintf("Mac 醒來（中斷 %d 分鐘）", int(math.RoundToEven(gap/60))))
		}
	}

	_, err := os.Stat(filepath.Join(state, "heartbeat.pause"))
	paused := err == nil
	reopened := false
	if !appRunning {
		if paused {
			event("Claude 沒開（已暫停自動重開）")
		} else {
			// -g: do not bring it to the front; -j: launch hidden.
			var stderr strings.Builder
			cmd := exec.Command("open", "-g", "-j", "-b", "com.anthropic.claudefordesktop")
			cmd.Stderr = &stderr
			if reopened = cmd.Run() == nil; reopened {
				event("Claude 沒開，已在背景重新打開")
			} else {
				event("Claude 沒開，重開失敗：" + prefix(strings.TrimSpace(stderr.String()), 80))
			}
		}
	}

	var rcServe *bool
	if b, err := os.ReadFile(filepath.Join(home, "Library/Application Support/Claude/remote-control-state.json")); err == nil {
		var rc struct {
			Identities map[string]struct {
				Serve string `json:"serve"`
			} `json:"identities"`
		}
		if decode(b, &rc) {
			on := false
			for _, id := range rc.Identities {
				on = on || id.Serve == "on"
			}
			rcServe = &on
		}
	}

	conn, err := net.DialTimeout("tcp", "api.anthropic.com:443", 5*time.Second)
	online := err == nil
	if online {
		conn.Close()
	}
	if prev.Online != nil && online != *prev.Online {
		event(map[bool]string{true: "網路恢復", false: "連不到 Anthropic"}[online])
	}
	if prev.RCServe != nil && (rcServe == nil || *rcServe != *prev.RCServe) {
		event(map[bool]string{true: "Remote Control 開啟", false: "Remote Control 關閉"}[rcServe != nil && *rcServe])
	}

	assertions, _ := exec.Command("pmset", "-g", "assertions").Output()
	keepAwake := false
	for _, l := range strings.Split(string(assertions), "\n") {
		keepAwake = keepAwake || strings.Contains(l, "(caffeinate)") && strings.Contains(l, "PreventSystemSleep")
	}
	batt, _ := exec.Command("pmset", "-g", "batt").Output()
	// Only report a missing keep-awake when one is installed (the installer makes it optional).
	agents, _ := filepath.Glob(filepath.Join(home, "Library/LaunchAgents/*keepawake*.plist"))
	agents = slices.DeleteFunc(agents, func(p string) bool { return strings.HasPrefix(filepath.Base(p), ".") })

	st := beat{Beat: stamp, AppRunning: appRunning || reopened, Reopened: reopened, SessionProcs: sessionProcs,
		RCServe: rcServe, Online: online, KeepAwake: keepAwake, KeepAwakeExpected: len(agents) > 0,
		OnAC: strings.Contains(string(batt), "AC Power"), Paused: paused, Beats: prev.Beats + 1,
		Since: cmp.Or(prev.Since, stamp), Events: events[max(0, len(events)-20):]}
	if st.Events == nil {
		st.Events = [][2]string{}
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
