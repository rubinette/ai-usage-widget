package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite each case's want/ from this program's output")

// TestExport runs export on each case in testdata/export and compares the ledger and the widget folder it writes with
// the case's want/. EXPORT_CASES (a glob) runs other cases in the same layout instead, such as a snapshot of your own
// data. A case:
//
//	now      the time export runs at (RFC 3339)
//	home/    $HOME. A folder name under .claude/projects containing _HOME_ gets the home path there, "/" as "-".
//	state/   the files next to the executable (ledger, price cache, widget script)
//	mtimes   optional: "<minutes before now>\t<path under home>" lines; every other file then gets now - 1 minute
//	want/    usage-daily.csv and widget/, the folder export writes ai-usage.json and the page scripts to
func TestExport(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	time.Local = loc
	pattern := "testdata/export/*"
	if v := os.Getenv("EXPORT_CASES"); v != "" {
		pattern = v
	}
	cases, _ := filepath.Glob(pattern)
	if len(cases) == 0 {
		t.Fatalf("no cases match %s", pattern)
	}
	for _, dir := range cases {
		t.Run(filepath.Base(dir), func(t *testing.T) { runCase(t, dir) })
	}
}

func runCase(t *testing.T, dir string) {
	b, err := os.ReadFile(filepath.Join(dir, "now"))
	if err != nil {
		t.Fatal(err)
	}
	now, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	now = now.In(time.Local)
	tmp := t.TempDir()
	e := env{now: now, home: filepath.Join(tmp, "home"), state: filepath.Join(tmp, "state"), widget: filepath.Join(tmp, "widget"),
		days: 90, pageScripts: true}
	prefix := strings.ReplaceAll(e.home, "/", "-")
	copyTree(t, filepath.Join(dir, "home"), e.home, func(rel string) string {
		if strings.HasPrefix(rel, ".claude/projects/") {
			return strings.ReplaceAll(rel, "_HOME_", prefix)
		}
		return rel
	})
	copyTree(t, filepath.Join(dir, "state"), e.state, func(rel string) string { return rel })
	if err := os.MkdirAll(e.widget, 0o755); err != nil {
		t.Fatal(err)
	}
	setMtimes(t, filepath.Join(dir, "mtimes"), e.home, prefix, now)
	t.Setenv("HOME", e.home)

	if err := export(e); err != nil {
		t.Fatal(err)
	}

	got := map[string][]byte{"usage-daily.csv": read(t, filepath.Join(e.state, "usage-daily.csv"))}
	if b, err := os.ReadFile(filepath.Join(e.state, "antigravity-daily.csv")); err == nil {
		got["antigravity-daily.csv"] = b
	}
	for _, f := range files(t, e.widget) {
		got["widget/"+f] = read(t, filepath.Join(e.widget, f))
	}
	want := map[string][]byte{}
	for _, f := range files(t, filepath.Join(dir, "want")) {
		want[f] = read(t, filepath.Join(dir, "want", f))
	}
	if *update {
		os.RemoveAll(filepath.Join(dir, "want"))
		for f, b := range got {
			if strings.HasSuffix(f, ".json") {
				var v any
				json.Unmarshal(b, &v)
				b, _ = json.MarshalIndent(v, "", " ")
			}
			p := filepath.Join(dir, "want", f)
			os.MkdirAll(filepath.Dir(p), 0o755)
			if err := os.WriteFile(p, b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	for _, f := range sortedKeys(want, got) {
		switch w, g := want[f], got[f]; {
		case w == nil:
			t.Errorf("%s: written, not in want/", f)
		case g == nil:
			t.Errorf("%s: in want/, not written", f)
		case strings.HasSuffix(f, ".json"):
			var wv, gv any
			if err := json.Unmarshal(w, &wv); err != nil {
				t.Fatal(f, err)
			}
			if err := json.Unmarshal(g, &gv); err != nil {
				t.Fatal(f, err)
			}
			for _, d := range jsonDiff(wv, gv, "") {
				t.Errorf("%s: %s", f, d)
			}
		case !bytes.Equal(w, g):
			t.Errorf("%s differs:\nwant %q\n got %q", f, w, g)
		}
	}
}

// jsonDiff lists where two decoded JSON values differ. Numbers compare by value, so 5.0 equals 5.
func jsonDiff(want, got any, path string) []string {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			break
		}
		var out []string
		for _, k := range sortedKeys(w, g) {
			wv, inW := w[k]
			gv, inG := g[k]
			if !inW || !inG {
				out = append(out, fmt.Sprintf("%s.%s: want present=%v, got present=%v", path, k, inW, inG))
				continue
			}
			out = append(out, jsonDiff(wv, gv, path+"."+k)...)
		}
		return out
	case []any:
		g, ok := got.([]any)
		if !ok || len(w) != len(g) {
			break
		}
		var out []string
		for i := range w {
			out = append(out, jsonDiff(w[i], g[i], path+"["+strconv.Itoa(i)+"]")...)
		}
		return out
	}
	if !reflect.DeepEqual(want, got) {
		w, _ := json.Marshal(want)
		g, _ := json.Marshal(got)
		return []string{fmt.Sprintf("%s: want %.300s, got %.300s", path, w, g)}
	}
	return nil
}

func sortedKeys[V any](ms ...map[string]V) []string {
	var keys []string
	for _, m := range ms {
		for k := range m {
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	slices.Sort(keys)
	return keys
}

// copyTree copies src to dst, keeping modification times; name maps each path relative to src to its new one.
func copyTree(t *testing.T, src, dst string, name func(string) string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, name(rel))
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		b, err := os.ReadFile(p)
		if err == nil {
			err = os.WriteFile(to, b, info.Mode().Perm())
		}
		if err == nil {
			err = os.Chtimes(to, info.ModTime(), info.ModTime())
		}
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// setMtimes applies a case's mtimes file, if it has one.
func setMtimes(t *testing.T, path, home, prefix string, now time.Time) {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	ago := map[string]float64{}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line == "" {
			continue
		}
		mins, rel, ok := strings.Cut(line, "\t")
		m, err := strconv.ParseFloat(mins, 64)
		if !ok || err != nil {
			t.Fatalf("mtimes: bad line %q", line)
		}
		ago[filepath.Join(home, strings.ReplaceAll(rel, "_HOME_", prefix))] = m
	}
	filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			m, ok := ago[p]
			if !ok {
				m = 1
			}
			at := now.Add(-time.Duration(m * float64(time.Minute)))
			if err := os.Chtimes(p, at, at); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	})
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, rel)
		}
		return nil
	})
	return out
}

func read(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestSkipPages: a skipped page gets no script, and the copy an earlier export wrote is deleted, as is the copy of
// a page name that earlier versions used.
func TestSkipPages(t *testing.T) {
	e := env{state: t.TempDir(), widget: t.TempDir(), pageScripts: true, skipPages: []string{"Codex", "Antigravity"}}
	js := []byte("Script.setWidget(pageFromName())")
	if err := os.WriteFile(filepath.Join(e.state, widgetScript), js, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, old := range []string{"AI Token 用量・Codex.js", "AI Token 用量・趣味.js", "AI Token 用量・Claude 趣味.js", "AI Token 用量・Claude 速度.js"} {
		if err := os.WriteFile(filepath.Join(e.widget, old), js, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyScripts(e); err != nil {
		t.Fatal(err)
	}
	got := files(t, e.widget)
	want := []string{"AI Token 用量.js", "AI Token 用量・Antigravity 費用.js", "AI Token 用量・Antigravity 額度.js", "AI Token 用量・Claude.js", "AI Token 用量・Claude 額度.js", "AI Token 用量・Claude 費用.js", "AI Token 用量・Codex 額度.js"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("widget folder = %q, want %q", got, want)
	}
}

func TestClaudeLast30CostLedgerFallback(t *testing.T) {
	now := othersNow(t)
	tmp := t.TempDir()
	e := env{now: now, home: filepath.Join(tmp, "home"), state: filepath.Join(tmp, "state"), widget: filepath.Join(tmp, "widget"), days: 90}
	proj := filepath.Join(e.home, ".claude/projects/proj-a")
	bin := filepath.Join(e.home, ".local/bin")
	for _, d := range []string{proj, bin, e.state, e.widget} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"claude", "codex", "agy"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", e.home)
	t.Setenv("PATH", "/usr/bin:/bin")

	line := `{"type":"assistant","timestamp":"2026-11-29T08:00:00Z","requestId":"req-1","message":{"id":"msg-1","model":"claude-sonnet-4-6","usage":{"input_tokens":1000000,"output_tokens":500000,"cache_creation_input_tokens":0,"cache_read_input_tokens":2000000}}}` + "\n"
	if err := os.WriteFile(filepath.Join(proj, "session.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := export(e); err != nil {
		t.Fatal(err)
	}
	readSum := func() summary {
		b := read(t, filepath.Join(e.widget, "ai-usage.json"))
		var s summary
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := readSum()
	// 1M * $3 + 0.5M * $15 + 2M * $0.3 = $11.10; nocache = 3M * $3 + 0.5M * $15 = $16.50
	if first.CostUSD != 11.1 || first.CostNoCacheUSD != 16.5 {
		t.Fatalf("first CostUSD=%v CostNoCacheUSD=%v, want 11.1, 16.5", first.CostUSD, first.CostNoCacheUSD)
	}

	// Remove all Claude transcripts and re-run export: ledger fallback keeps last-30d costs.
	if err := os.RemoveAll(filepath.Join(e.home, ".claude")); err != nil {
		t.Fatal(err)
	}
	if err := export(e); err != nil {
		t.Fatal(err)
	}
	after := readSum()
	if after.CostUSD != 11.1 || after.CostNoCacheUSD != 16.5 {
		t.Fatalf("after cleanup CostUSD=%v CostNoCacheUSD=%v, want 11.1, 16.5", after.CostUSD, after.CostNoCacheUSD)
	}
	if len(after.Costs.Models) != 1 || after.Costs.Models[0][0] != "claude-sonnet-4-6" || after.Costs.Models[0][1] != 11.1 {
		t.Fatalf("after cleanup Costs.Models = %+v", after.Costs.Models)
	}
	if after.Costs.Daily[28][1] != 11.1 {
		t.Fatalf("after cleanup Costs.Daily[28] = %+v, want [2026-11-29 11.1]", after.Costs.Daily[28])
	}
}

func TestTrimLogFile(t *testing.T) {
	dir := t.TempDir()

	// Missing file is left absent.
	missing := filepath.Join(dir, "missing.log")
	trimLogFile(missing, 100, 50)
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("expected missing log not to be created, got err=%v", err)
	}

	// Under-limit file is left untouched.
	small := filepath.Join(dir, "small.log")
	if err := os.WriteFile(small, []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	trimLogFile(small, 100, 50)
	if got := string(read(t, small)); got != "line1\nline2\n" {
		t.Fatalf("small log changed: %q", got)
	}

	// Over-limit file keeps newest complete lines within keepBytes.
	large := filepath.Join(dir, "large.log")
	var b strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&b, "entry-%02d: payload line\n", i)
	}
	if err := os.WriteFile(large, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	trimLogFile(large, 200, 120)
	trimmed := string(read(t, large))
	if len(trimmed) == 0 || len(trimmed) > 120 {
		t.Fatalf("trimmed len = %d, want 1..120", len(trimmed))
	}
	if !strings.HasPrefix(trimmed, "entry-") {
		t.Fatalf("trimmed log did not align on line boundary: %q", trimmed)
	}
	if !strings.HasSuffix(trimmed, "entry-39: payload line\n") {
		t.Fatalf("trimmed log lost newest entry: %q", trimmed)
	}
}

func TestExportLockAndAtomicWrite(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "ledger.csv")
	if err := writeAtomic(target, []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := string(read(t, target)); got != "ok\n" {
		t.Fatalf("writeAtomic = %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("leftover temp files: %v", entries)
	}

	// Preserve existing symlinks by writing through to the symlink target.
	symTarget := filepath.Join(dir, "real-ledger.csv")
	if err := os.WriteFile(symTarget, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	symLink := filepath.Join(dir, "link-ledger.csv")
	if err := os.Symlink(symTarget, symLink); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(symLink, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(symLink); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("writeAtomic replaced symlink with regular file: %v", err)
	}
	if got := string(read(t, symTarget)); got != "new\n" {
		t.Fatalf("symlink target content = %q, want new", got)
	}

	rel, locked, err := acquireExportLock(dir)
	if err != nil || !locked {
		t.Fatalf("first lock failed: locked=%v err=%v", locked, err)
	}
	_, secondLocked, err := acquireExportLock(dir)
	if err != nil || secondLocked {
		t.Fatalf("contended lock should skip cleanly: locked=%v err=%v", secondLocked, err)
	}
	rel()
	rel2, thirdLocked, err := acquireExportLock(dir)
	if err != nil || !thirdLocked {
		t.Fatalf("lock after release failed: locked=%v err=%v", thirdLocked, err)
	}
	rel2()
}

func TestClaudeMonthsMatchesRowCosts(t *testing.T) {
	now := othersNow(t)
	tmp := t.TempDir()
	e := env{now: now, home: filepath.Join(tmp, "home"), state: filepath.Join(tmp, "state"), widget: filepath.Join(tmp, "widget"), days: 90}
	proj := filepath.Join(e.home, ".claude/projects/proj-a")
	bin := filepath.Join(e.home, ".local/bin")
	for _, d := range []string{proj, bin, e.state, e.widget} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"claude", "codex", "agy"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", e.home)
	t.Setenv("PATH", "/usr/bin:/bin")

	// Dated Haiku 4-5 with [1m] suffix and 1h cache write (2x) in Nov 2026.
	line := `{"type":"assistant","timestamp":"2026-11-29T08:00:00Z","requestId":"req-dated","message":{"id":"msg-dated","model":"claude-haiku-4-5-20251001[1m]","usage":{"input_tokens":1000000,"output_tokens":0,"cache_creation_input_tokens":1000000,"cache_read_input_tokens":0,"cache_creation":{"ephemeral_1h_input_tokens":1000000}}}}` + "\n"
	if err := os.WriteFile(filepath.Join(proj, "session.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := export(e); err != nil {
		t.Fatal(err)
	}
	b := read(t, filepath.Join(e.widget, "ai-usage.json"))
	var s summary
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	// claude-haiku-4-5: 1M * $1 + 1M * $2 (1h write) = $3.00
	if s.CostUSD != 3.0 || len(s.Costs.Months) != 1 || s.Costs.Months[0][1] != 3.0 {
		t.Fatalf("CostUSD=%v Months=%+v, want 3.0", s.CostUSD, s.Costs.Months)
	}
}

func TestCurrentStreakAndLedgerSpan(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 10, 0, 0, time.Local)

	// Active today + yesterday -> 2
	if got := currentStreak(now, map[string]int64{"2026-12-09": 100, "2026-12-08": 200}); got != 2 {
		t.Fatalf("active today+yesterday = %d, want 2", got)
	}
	// Inactive today + active yesterday + 2 days ago -> holds 2 after midnight
	if got := currentStreak(now, map[string]int64{"2026-12-08": 200, "2026-12-07": 300}); got != 2 {
		t.Fatalf("inactive today+active yesterday = %d, want 2", got)
	}
	// Inactive today + inactive yesterday + active 2 days ago -> 0
	if got := currentStreak(now, map[string]int64{"2026-12-07": 300}); got != 0 {
		t.Fatalf("inactive today+yesterday = %d, want 0", got)
	}
	// Empty map and zero-token entries -> 0 / 0 / ""
	if got := currentStreak(now, map[string]int64{"2026-12-09": 0, "2026-12-08": 0}); got != 0 {
		t.Fatalf("zero-token streak = %d, want 0", got)
	}
	if days, since := ledgerSpan(map[string]int64{"2026-12-09": 0}); days != 0 || since != "" {
		t.Fatalf("zero-token ledgerSpan = (%d, %q), want (0, \"\")", days, since)
	}
	// Unordered multi-day map with a zero-token row counts only tok > 0 and picks earliest date
	days, since := ledgerSpan(map[string]int64{
		"2026-12-05": 0,
		"2026-11-30": 500,
		"2026-10-29": 100,
		"2026-12-09": 300,
	})
	if days != 3 || since != "2026-10-29" {
		t.Fatalf("ledgerSpan = (%d, %q), want (3, \"2026-10-29\")", days, since)
	}
}
