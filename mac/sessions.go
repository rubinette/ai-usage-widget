package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// liveSession is a Claude Desktop Code-tab session that is running or waiting on the user, for the status page.
type liveSession struct {
	Title  string `json:"title"`
	State  string `json:"state"` // question, approval, decide, unread or running
	Ask    string `json:"ask"`
	Bridge string `json:"bridge"` // its Remote Control session id
	At     string `json:"at"`
}

var stateOrder = map[string]int{"question": 0, "approval": 1, "decide": 2, "unread": 3, "running": 4}

// sessionMeta is a Claude Desktop session record (local_<id>.json), an internal format that may change.
type sessionMeta struct {
	Title                     string   `json:"title"`
	CLISessionID              string   `json:"cliSessionId"`
	LastActivityAt            float64  `json:"lastActivityAt"` // ms
	LastFocusedAt             float64  `json:"lastFocusedAt"`
	LastTurnEdgeAt            float64  `json:"lastTurnEdgeAt"`
	IsArchived                bool     `json:"isArchived"`
	InterruptedAwaitingPerson bool     `json:"interruptedAwaitingPerson"`
	RemoteControlUserEnabled  *bool    `json:"remoteControlUserEnabled"`
	RemoteControlAutoEligible bool     `json:"remoteControlAutoEligible"`
	BridgeSessionIDs          []string `json:"bridgeSessionIds"`
}

// liveSessions lists the sessions of the last 7 days that need you or are running, from Claude Desktop's records and
// the tail of each session's transcript, and counts the recent ones reachable through Remote Control. A record it
// cannot read is skipped: the status page is optional.
func liveSessions(e env) ([]liveSession, int) {
	base := filepath.Join(e.home, "Library/Application Support/Claude/claude-code-sessions")
	root := filepath.Join(e.home, ".claude/projects")
	out, remote := []liveSession{}, 0
	for _, path := range sessionRecords(base) {
		var m sessionMeta
		b, err := os.ReadFile(path)
		if err == nil && !decode(b, &m) {
			err = errors.New("not a session record")
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "live_sessions:", path, err)
			continue
		}
		if m.IsArchived || float64(e.now.UnixMilli())-m.LastActivityAt > 7*86400e3 {
			continue
		}
		// Remote Control: switched on for this session, or left at the default and eligible for it.
		rc := m.RemoteControlUserEnabled != nil && *m.RemoteControlUserEnabled ||
			m.RemoteControlUserEnabled == nil && m.RemoteControlAutoEligible
		if rc {
			remote++
		}
		state, ask, err := sessionState(m, root, e.now)
		if err != nil {
			fmt.Fprintln(os.Stderr, "live_sessions:", path, err)
			continue
		}
		if state == "idle" {
			continue
		}
		x := liveSession{Title: cmp.Or(m.Title, "（未命名）"), State: state, Ask: prefix(ask, 80),
			At: time.UnixMicro(int64(m.LastActivityAt * 1000)).In(time.Local).Format(minuteLayout)}
		if rc && len(m.BridgeSessionIDs) > 0 {
			x.Bridge = m.BridgeSessionIDs[len(m.BridgeSessionIDs)-1]
		}
		out = append(out, x)
	}
	slices.SortStableFunc(out, func(a, b liveSession) int {
		return cmp.Or(cmp.Compare(stateOrder[a.State], stateOrder[b.State]), cmp.Compare(a.At, b.At))
	})
	return out, remote
}

// sessionRecords lists base/*/*/local_*.json in name order.
func sessionRecords(base string) []string {
	var out []string
	for _, a := range entries(base) {
		if !isDir(base, a) {
			continue
		}
		da := filepath.Join(base, a.Name())
		for _, b := range entries(da) {
			if !isDir(da, b) {
				continue
			}
			db := filepath.Join(da, b.Name())
			for _, f := range entries(db) {
				if ok, _ := filepath.Match("local_*.json", f.Name()); ok {
					out = append(out, filepath.Join(db, f.Name()))
				}
			}
		}
	}
	return out
}

// sessionState reads where a session stands from the last 400 KB of its transcript.
func sessionState(m sessionMeta, root string, now time.Time) (state, ask string, err error) {
	state = "idle"
	if tp := findTranscript(root, m.CLISessionID); tp != "" {
		info, err := os.Stat(tp)
		if err != nil {
			return "", "", err
		}
		idle := now.Sub(info.ModTime()).Minutes()
		lines, err := tail(tp, 400_000)
		if err != nil {
			return "", "", err
		}
		var lastStop *string
		hasLast := false
		pending := map[string]string{} // tool calls without a result yet: id → tool name
		for _, ln := range lines {
			if !strings.Contains(ln, `"type":"assistant"`) && !strings.Contains(ln, `"type":"user"`) {
				continue
			}
			var d struct {
				Type        string          `json:"type"`
				IsSidechain bool            `json:"isSidechain"`
				Message     json.RawMessage `json:"message"`
			}
			if !decode([]byte(ln), &d) || d.IsSidechain {
				continue
			}
			var msg struct {
				StopReason *string         `json:"stop_reason"`
				Content    json.RawMessage `json:"content"`
			}
			decode(d.Message, &msg)
			bs, isList := listBlocks(msg.Content)
			switch {
			case d.Type == "assistant":
				if len(d.Message) == 0 {
					return "", "", errors.New("assistant line without a message")
				}
				hasLast, lastStop = !isNull(d.Message), msg.StopReason
				for _, b := range bs {
					if b.Type == "tool_use" {
						pending[b.ID] = b.Name
						if strings.HasSuffix(b.Name, "wrap_up") {
							ask = b.Input.Ask
						}
					}
				}
			case isList:
				for _, b := range bs {
					if b.Type == "tool_result" {
						delete(pending, b.ToolUseID)
					}
				}
			default:
				ask = "" // a new user prompt starts a new turn
			}
		}
		waiting := func(names ...string) bool {
			for _, n := range pending {
				if slices.Contains(names, n) {
					return true
				}
			}
			return false
		}
		ended := hasLast && lastStop != nil && *lastStop == "end_turn" && len(pending) == 0
		switch {
		case waiting("AskUserQuestion", "ExitPlanMode"):
			state = "question"
		case len(pending) > 0 && idle > 2 && !waiting("Bash", "Agent", "Workflow", "Monitor"):
			state = "approval"
		case !ended && idle < 15:
			state = "running"
		case ended && ask != "":
			state = "decide"
		case ended && m.LastFocusedAt < m.LastTurnEdgeAt:
			state = "unread"
		}
	}
	if m.InterruptedAwaitingPerson && state == "idle" {
		state = "decide"
	}
	return state, ask, nil
}

// findTranscript returns root/*/<id>.jsonl, the first project folder holding it, or "".
func findTranscript(root, id string) string {
	if id == "" {
		return ""
	}
	for _, e := range entries(root) {
		p := filepath.Join(root, e.Name(), id+".jsonl")
		if _, err := os.Lstat(p); err == nil && isDir(root, e) {
			return p
		}
	}
	return ""
}

// tail returns the complete lines in the last n bytes of a file.
func tail(path string, n int64) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if _, err := f.Seek(max(0, info.Size()-n), io.SeekStart); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(b), "\n")
	return lines[1:], nil // the first is cut, or the file's first line (always skipped)
}
