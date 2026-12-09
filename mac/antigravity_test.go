package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExportAntigravityPresence(t *testing.T) {
	now := othersNow(t)

	t.Run("absent when no CLI, CLI brain dir, or ledger (ignores App and IDE dirs)", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		tmp := t.TempDir()
		e := env{now: now, home: filepath.Join(tmp, "home"), state: filepath.Join(tmp, "state"), days: 90}
		os.MkdirAll(filepath.Join(e.home, ".gemini/antigravity/brain/app-conv/.system_generated/logs"), 0o755)
		os.MkdirAll(filepath.Join(e.home, ".gemini/antigravity-ide/brain/ide-conv/.system_generated/logs"), 0o755)
		os.MkdirAll(e.state, 0o755)

		got, err := exportAntigravity(e, prices{})
		if err != nil {
			t.Fatal(err)
		}
		if got != nil {
			t.Fatalf("got %+v, want nil", got)
		}
		if _, err := os.Stat(filepath.Join(e.state, "antigravity-daily.csv")); !os.IsNotExist(err) {
			t.Fatalf("expected no antigravity-daily.csv, got err=%v", err)
		}
		if _, err := os.Stat(filepath.Join(e.state, "gemini-prices.json")); !os.IsNotExist(err) {
			t.Fatalf("expected no gemini-prices.json when absent, got err=%v", err)
		}
	})

	t.Run("present with CLI and legacy zero-token transcripts encodes empty slices and no CSV", func(t *testing.T) {
		tmp := t.TempDir()
		e := env{now: now, home: filepath.Join(tmp, "home"), state: filepath.Join(tmp, "state"), days: 90}
		bin := filepath.Join(e.home, ".local/bin")
		logDir := filepath.Join(e.home, ".gemini/antigravity-cli/brain/legacy-conv/.system_generated/logs")
		os.MkdirAll(bin, 0o755)
		os.MkdirAll(logDir, 0o755)
		os.MkdirAll(e.state, 0o755)
		os.WriteFile(filepath.Join(bin, "agy"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
		os.WriteFile(filepath.Join(logDir, "transcript.jsonl"), []byte(
			`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T04:00:00Z","content":"hi"}`+"\n",
		), 0o644)

		got, err := exportAntigravity(e, prices{})
		if err != nil {
			t.Fatal(err)
		}
		if got == nil {
			t.Fatal("got nil, want non-nil antigravityUsage")
		}
		b, _ := json.Marshal(got)
		if !bytes.Contains(b, []byte(`"daily":[]`)) || !bytes.Contains(b, []byte(`"models":[]`)) {
			t.Fatalf("expected empty JSON arrays for daily and models, got %s", b)
		}
		if !bytes.Contains(b, []byte(`"costs":{"daily":[],"models":[],"months":[]`)) {
			t.Fatalf("expected empty JSON arrays inside costs, got %s", b)
		}
		if _, err := os.Stat(filepath.Join(e.state, "antigravity-daily.csv")); !os.IsNotExist(err) {
			t.Fatalf("expected no antigravity-daily.csv when 0 rows, got err=%v", err)
		}
		if _, err := os.Stat(filepath.Join(e.state, "gemini-prices.json")); !os.IsNotExist(err) {
			t.Fatalf("expected no gemini-prices.json when fetchPrices is false, got err=%v", err)
		}
	})
}

func TestExportAntigravityScanningAndLedger(t *testing.T) {
	now := othersNow(t) // 2026-11-30 15:04:05 +08:00
	tmp := t.TempDir()
	e := env{now: now, home: filepath.Join(tmp, "home"), state: filepath.Join(tmp, "state"), days: 90}
	os.MkdirAll(e.state, 0o755)

	writeTranscript := func(relDir, cid, content string, mtime time.Time) {
		t.Helper()
		p := filepath.Join(e.home, relDir, cid, ".system_generated/logs/transcript.jsonl")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if !mtime.IsZero() {
			os.Chtimes(p, mtime, mtime)
		}
	}

	// Pre-existing ledger with an older cleaned-up day (2026-11-28) and an outdated count for 2026-11-29.
	oldLedger := strings.Join([]string{
		"date,model,app,input,output,cache_write,cache_read,replies",
		"2026-11-28,gemini-4-neon-xhigh,CLI,100,20,0,500,1",
		"2026-11-29,gemini-4-neon-xhigh,CLI,10,5,0,20,1",
		"2026-10-01,gemini-4-neon-high,CLI,1000,200,0,0,2",
		"",
	}, "\r\n")
	os.WriteFile(filepath.Join(e.state, "antigravity-daily.csv"), []byte(oldLedger), 0o644)

	// Huge >128KB content line to verify bufio.NewReaderSize handles lines >64KB without failing.
	bigContent := strings.Repeat("x", 150*1024)

	// CLI main conversation:
	// - 2026-11-29T16:30:00Z is 2026-11-30 00:30+08:00 (local timezone rollover!)
	// - 2026-11-29T10:00:00Z is 2026-11-29 18:00+08:00 (larger than ledger's 2026-11-29 row, so replaces it)
	// - RUNNING / PENDING / USER_INPUT / negative / malformed / old (>90d) lines must be skipped or clamped.
	cliMain := strings.Join([]string{
		`{"step_index":0,"type":"USER_INPUT","status":"DONE","created_at":"2026-11-29T10:00:00Z","content":"hello"}`,
		`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-29T10:00:00Z","model":"gemini-4-neon-xhigh","input_tokens":50,"output_tokens":10,"cache_read_tokens":100,"content":"` + bigContent + `"}`,
		`{"step_index":2,"type":"PLANNER_RESPONSE","status":"RUNNING","created_at":"2026-11-30T04:00:00Z","model":"gemini-4-neon-xhigh","input_tokens":999,"output_tokens":999,"cache_read_tokens":999}`,
		`{"step_index":3,"type":"PLANNER_RESPONSE","status":"PENDING","created_at":"2026-11-30T04:01:00Z","model":"gemini-4-neon-xhigh","input_tokens":999,"output_tokens":999,"cache_read_tokens":999}`,
		`{"step_index":4,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-29T16:30:00Z","model":"gemini-4-neon-xhigh","input_tokens":200,"output_tokens":50,"cache_read_tokens":300}`,
		`{"step_index":5,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T05:00:00Z","model":"gemini-4-neon-xhigh","input_tokens":-5,"output_tokens":40,"cache_read_tokens":10,"thinking":123}`,
		`{"step_index":6,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"not-a-date","model":"gemini-4-neon-xhigh","input_tokens":100}`,
		`{"step_index":7,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-06-01T00:00:00Z","model":"gemini-4-neon-xhigh","input_tokens":9999}`,
		`{not valid json "PLANNER_RESPONSE"`,
		"",
	}, "\n")
	writeTranscript(".gemini/antigravity-cli/brain", "conv-main", cliMain, time.Time{})

	// Forked conversation sharing step 1 & step 4 verbatim + adding step 6 on 2026-11-30.
	cliFork := strings.Join([]string{
		`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-29T10:00:00Z","model":"gemini-4-neon-xhigh","input_tokens":50,"output_tokens":10,"cache_read_tokens":100}`,
		`{"step_index":4,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-29T16:30:00Z","model":"gemini-4-neon-xhigh","input_tokens":200,"output_tokens":50,"cache_read_tokens":300}`,
		`{"step_index":6,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T06:00:00Z","model":"gemini-3.5-flash-lite","input_tokens":30,"output_tokens":20,"cache_read_tokens":0}`,
		"",
	}, "\n")
	writeTranscript(".gemini/antigravity-cli/brain", "conv-fork", cliFork, time.Time{})

	// Subagent in separate CLI folder, same timestamp as fork step 6 but different step/model/tokens: must count!
	cliSub := `{"step_index":2,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T06:00:00Z","model":"gemini-4-hydrogen-high","input_tokens":400,"output_tokens":100,"cache_read_tokens":500}` + "\n"
	writeTranscript(".gemini/antigravity-cli/brain", "sub-1", cliSub, time.Time{})

	// CLI conversation with empty model -> "unknown"
	unknownModelConv := `{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T06:30:00Z","input_tokens":10,"output_tokens":5,"cache_read_tokens":0}` + "\n"
	writeTranscript(".gemini/antigravity-cli/brain", "unknown-model-1", unknownModelConv, time.Time{})

	// App and IDE conversations must be ignored in CLI-only mode.
	writeTranscript(".gemini/antigravity/brain", "app-ignored",
		`{"step_index":9,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T07:00:00Z","model":"ignored-app-model","input_tokens":7777,"output_tokens":888,"cache_read_tokens":9999}`+"\n",
		time.Time{})
	writeTranscript(".gemini/antigravity-ide/brain", "ide-ignored",
		`{"step_index":10,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T07:05:00Z","model":"ignored-ide-model","input_tokens":5555,"output_tokens":666,"cache_read_tokens":7777}`+"\n",
		time.Time{})

	// File whose mtime is older than e.days must be skipped completely.
	oldMtime := now.AddDate(0, 0, -95)
	writeTranscript(".gemini/antigravity-cli/brain", "conv-old-mtime",
		`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T06:30:00Z","model":"ignored","input_tokens":9999}`+"\n",
		oldMtime)

	got, err := exportAntigravity(e, prices{})
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("got nil")
	}
	if _, err := os.Stat(filepath.Join(e.state, "gemini-prices.json")); !os.IsNotExist(err) {
		t.Fatalf("expected no gemini-prices.json when fetchPrices is false, got err=%v", err)
	}

	// Verify 182 days ending 2026-11-30.
	if len(got.Daily) != calendarDays {
		t.Fatalf("len(Daily) = %d, want %d", len(got.Daily), calendarDays)
	}
	if first, last := got.Daily[0][0], got.Daily[len(got.Daily)-1][0]; first != "2026-06-02" || last != "2026-11-30" {
		t.Fatalf("Daily span = %v..%v, want 2026-06-02..2026-11-30", first, last)
	}

	// Today (2026-11-30):
	// cliMain step 4 (in 200, out 50, cr 300) + step 5 (in 0, out 40, cr 10) = 600
	// cliFork step 6 (in 30, out 20, cr 0) = 50
	// cliSub (in 400, out 100, cr 500) = 1000
	// unknownModelConv (in 10, out 5, cr 0) = 15
	// Total today = 1665 (actual: 200+50+0+40+30+20+400+100+10+5 = 855, cache: 300+10+500 = 810, replies: 5)
	if got.Today.Input != 640 || got.Today.Output != 215 || got.Today.CacheRead != 810 ||
		got.Today.Actual != 855 || got.Today.Cache != 810 || got.Today.Total != 1665 || got.Today.Replies != 5 {
		t.Fatalf("Today = %+v, want in=640 out=215 cr=810 actual=855 cache=810 total=1665 replies=5", got.Today)
	}
	// 2026-11-29 = 50+10+100 = 160; 2026-11-28 (from ledger) = 100+20+500 = 620.
	// Last30 = 1665 + 160 + 620 = 2445; Prev30 = 0; Lifetime = 2445 + 1200 (2026-10-01) = 3645.
	if got.Last30.Total != 2445 || got.Prev30.Total != 0 || got.Lifetime != 3645 {
		t.Fatalf("Last30=%d Prev30=%d Lifetime=%d, want 2445, 0, 3645", got.Last30.Total, got.Prev30.Total, got.Lifetime)
	}
	if got.Peak != 1665 {
		t.Fatalf("Peak = %d, want 1665", got.Peak)
	}
	// Consecutive days ending today: 11-28, 11-29, 11-30 => 3 days.
	if got.Streak != 3 || got.BestStreak != 3 {
		t.Fatalf("Streak=%d BestStreak=%d, want 3, 3", got.Streak, got.BestStreak)
	}
	if got.ActiveDays != 4 || got.Since != "2026-10-01" {
		t.Fatalf("ActiveDays=%d Since=%q, want 4, \"2026-10-01\"", got.ActiveDays, got.Since)
	}
	// Top models in last 30 days: gemini-4-neon-xhigh (620+160+600=1380), gemini-4-hydrogen-high (1000), gemini-3.5-flash-lite (50), unknown (15)
	if len(got.Models) != 4 || got.Models[0][0] != "gemini-4-neon-xhigh" || got.Models[0][1] != int64(1380) ||
		got.Models[1][0] != "gemini-4-hydrogen-high" || got.Models[1][1] != int64(1000) {
		t.Fatalf("Models = %+v", got.Models)
	}
	if got.CostUSD != 0 || got.CostNoCacheUSD != 0.01 {
		t.Fatalf("CostUSD=%v CostNoCacheUSD=%v, want 0, 0.01", got.CostUSD, got.CostNoCacheUSD)
	}
	if len(got.Costs.Daily) != 30 || got.Costs.Daily[0][0] != "2026-11-01" || got.Costs.Daily[29][0] != "2026-11-30" {
		t.Fatalf("Costs.Daily len=%d first=%v last=%v", len(got.Costs.Daily), got.Costs.Daily[0], got.Costs.Daily[29])
	}
	if len(got.Costs.Models) != 3 ||
		got.Costs.Models[0][0] != "gemini-4-neon" ||
		got.Costs.Models[1][0] != "gemini-4-hydrogen" ||
		got.Costs.Models[2][0] != "gemini-3.5-flash-lite" {
		t.Fatalf("Costs.Models = %+v", got.Costs.Models)
	}
	if len(got.Costs.Months) != 2 || got.Costs.Months[0] != ([3]any{"2026-10", 0.01, 1}) || got.Costs.Months[1] != ([3]any{"2026-11", 0.0, 3}) {
		t.Fatalf("Costs.Months = %+v", got.Costs.Months)
	}
	if got.Costs.Prices.Source != "builtin" {
		t.Fatalf("Costs.Prices.Source = %q, want builtin", got.Costs.Prices.Source)
	}

	// Re-running after deleting transcripts keeps all counts via antigravity-daily.csv ledger.
	os.RemoveAll(filepath.Join(e.home, ".gemini"))
	gotAfterClean, err := exportAntigravity(e, prices{})
	if err != nil {
		t.Fatal(err)
	}
	if gotAfterClean.Lifetime != 3645 || gotAfterClean.Last30.Total != 2445 || gotAfterClean.Today.Total != 1665 {
		t.Fatalf("after cleanup: %+v", gotAfterClean)
	}
}

func TestSummarizeAntigravityCosts(t *testing.T) {
	now := othersNow(t)
	gp := prices{
		base: map[string]price{
			"gemini-4-neon":     {3, 3.75, 6, 0.15, 15},
			"gemini-4-hydrogen": {1.5, 1.875, 3, 0.075, 7.5},
		},
		meta: priceMeta{Source: "official"},
	}
	cp := prices{
		base: map[string]price{
			"claude-sonnet-4-6": {3, 3.75, 6, 0.3, 15},
		},
	}
	var rows ordered[rowKey, counts]
	// 2M input ($6) + 1M output ($15) + 4M cache_read ($0.60) = $21.60; nocache = (6M*3 + 1M*15)/1e6 = $33.00
	*rows.at(rowKey{"2026-11-30", "gemini-4-neon-xhigh", "CLI"}) = counts{2_000_000, 1_000_000, 0, 4_000_000, 1}
	// 1M input ($1.50) + 1M output ($7.50) = $9.00; nocache = $9.00
	*rows.at(rowKey{"2026-11-29", "gemini-4-hydrogen-high", "CLI"}) = counts{1_000_000, 1_000_000, 0, 0, 1}
	// 1M input ($3) + 1M output ($15) = $18.00 (previous month)
	*rows.at(rowKey{"2026-10-15", "claude-sonnet-4-6", "CLI"}) = counts{1_000_000, 1_000_000, 0, 0, 1}

	got := summarizeAntigravity(now, &rows, nil, gp, cp)
	if got.CostUSD != 30.6 || got.CostNoCacheUSD != 42 {
		t.Fatalf("CostUSD=%v CostNoCacheUSD=%v, want 30.6, 42", got.CostUSD, got.CostNoCacheUSD)
	}
	if len(got.Costs.Daily) != 30 || got.Costs.Daily[28][1] != 9.0 || got.Costs.Daily[29][1] != 21.6 {
		t.Fatalf("Daily[28]=%v Daily[29]=%v", got.Costs.Daily[28], got.Costs.Daily[29])
	}
	if len(got.Costs.Models) != 2 || got.Costs.Models[0] != ([2]any{"gemini-4-neon", 21.6}) || got.Costs.Models[1] != ([2]any{"gemini-4-hydrogen", 9.0}) {
		t.Fatalf("Costs.Models = %+v", got.Costs.Models)
	}
	if len(got.Costs.Months) != 2 || got.Costs.Months[0] != ([3]any{"2026-10", 18.0, 1}) || got.Costs.Months[1] != ([3]any{"2026-11", 30.6, 2}) {
		t.Fatalf("Costs.Months = %+v", got.Costs.Months)
	}
	if got.Costs.Prices.Source != "official" {
		t.Fatalf("Source = %q, want official", got.Costs.Prices.Source)
	}
}

func TestExportAntigravityLongPromptAndTieredClaude(t *testing.T) {
	now := othersNow(t)
	tmp := t.TempDir()
	e := env{now: now, home: filepath.Join(tmp, "home"), state: filepath.Join(tmp, "state"), days: 90}
	os.MkdirAll(e.state, 0o755)

	cacheJSON := `{
		"fetched": "` + now.Format(secondsLayout) + `",
		"source": "test",
		"prices": {"gemini-3.1-pro-preview": [2, 2, 2, 0.2, 12]},
		"long": {"gemini-3.1-pro-preview": [4, 4, 4, 0.4, 18]},
		"long_threshold": 200000,
		"error": null
	}`
	if err := os.WriteFile(filepath.Join(e.state, "gemini-prices.json"), []byte(cacheJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	claudePrices := prices{
		base: map[string]price{
			"claude-sonnet-4-6": {3, 3.75, 6, 0.3, 15},
		},
	}

	logDir := filepath.Join(e.home, ".gemini/antigravity-cli/brain/conv-long/.system_generated/logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	transcript := strings.Join([]string{
		// 150k prompt (<= 200k): base rate $0.81, nocache $0.90
		`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T03:00:00Z","model":"gemini-3.1-pro-preview","input_tokens":100000,"output_tokens":50000,"cache_read_tokens":50000}`,
		// 300k prompt (> 200k): long rate $2.64, nocache $3.00
		`{"step_index":2,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T03:05:00Z","model":"gemini-3.1-pro-preview","input_tokens":200000,"output_tokens":100000,"cache_read_tokens":100000}`,
		// Tiered Claude model inside Antigravity: $4.50, nocache $4.50
		`{"step_index":3,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T03:10:00Z","model":"claude-sonnet-4-6-high","input_tokens":1000000,"output_tokens":100000,"cache_read_tokens":0}`,
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(logDir, "transcript.jsonl"), []byte(transcript), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := exportAntigravity(e, claudePrices)
	if err != nil {
		t.Fatal(err)
	}
	if got.CostUSD != 7.95 || got.CostNoCacheUSD != 8.4 {
		t.Fatalf("CostUSD=%v CostNoCacheUSD=%v, want 7.95, 8.4", got.CostUSD, got.CostNoCacheUSD)
	}
	if len(got.Costs.Models) != 2 ||
		got.Costs.Models[0] != ([2]any{"claude-sonnet-4-6", 4.5}) ||
		got.Costs.Models[1] != ([2]any{"gemini-3.1-pro-preview", 3.45}) {
		t.Fatalf("Costs.Models = %+v", got.Costs.Models)
	}
	if len(got.Costs.Months) != 1 || got.Costs.Months[0] != ([3]any{"2026-11", 7.95, 1}) {
		t.Fatalf("Costs.Months = %+v", got.Costs.Months)
	}

	// After transcript cleanup, ledger fallback retains base-rate cost estimates instead of dropping to $0.
	os.RemoveAll(filepath.Join(e.home, ".gemini"))
	afterClean, err := exportAntigravity(e, claudePrices)
	if err != nil {
		t.Fatal(err)
	}
	if afterClean.CostUSD != 6.93 {
		t.Fatalf("after cleanup CostUSD=%v, want 6.93", afterClean.CostUSD)
	}
}

func TestCheckAntigravityOutput(t *testing.T) {
	now := othersNow(t)
	runCheck := func(extraJSON string) (int, string) {
		t.Helper()
		p := filepath.Join(t.TempDir(), "ai-usage.json")
		body := `{"generated":"2026-11-30T15:00:00+08:00","last30":{"replies":1},"limits":[],"others":[]` + extraJSON + `}`
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		old := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w
		code := check(p, now)
		w.Close()
		os.Stdout = old
		out, _ := io.ReadAll(r)
		return code, string(out)
	}

	if code, out := runCheck(`,"antigravity":null`); code != 0 || strings.Contains(out, "Antigravity 用量") {
		t.Fatalf("null: code=%d out=%q", code, out)
	}
	if code, out := runCheck(`,"antigravity":{"daily":[],"last30":{},"prev30":{},"today":{},"models":[]}`); code != 0 || !strings.Contains(out, "[OK] Antigravity 用量：還沒有紀錄") {
		t.Fatalf("empty: code=%d out=%q", code, out)
	}
	if code, out := runCheck(`,"antigravity":{"daily":[["2026-11-30",20000]],"last30":{"actual":10000,"total":20000},"today":{"total":10000}}`); code != 0 ||
		!strings.Contains(out, "[OK] Antigravity 用量：近 30 天 2 萬 token（實際 1 萬，今天 1 萬）") {
		t.Fatalf("populated: code=%d out=%q", code, out)
	}
}

func TestCheckPriceErrors(t *testing.T) {
	now := othersNow(t)
	runCheck := func(body string) (int, string) {
		t.Helper()
		p := filepath.Join(t.TempDir(), "ai-usage.json")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		old := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w
		code := check(p, now)
		w.Close()
		os.Stdout = old
		out, _ := io.ReadAll(r)
		return code, string(out)
	}

	withErr := `{"generated":"2026-11-30T15:00:00+08:00","last30":{"replies":1},"costs":{"prices":{"source":"official","error":"curl timeout"}},"limits":[],"others":[],"antigravity":{"daily":[],"costs":{"prices":{"source":"builtin","error":"the pricing table could not be read (0 models)"}}}}`
	code, out := runCheck(withErr)
	if code != 0 {
		t.Fatalf("code=%d, want 0", code)
	}
	if !strings.Contains(out, "[--] Claude 牌價更新失敗（目前使用 上次快取）：curl timeout") {
		t.Fatalf("missing Claude price error warning in:\n%s", out)
	}
	if !strings.Contains(out, "[--] Antigravity 牌價更新失敗（目前使用 內建牌價）：the pricing table could not be read (0 models)") {
		t.Fatalf("missing Antigravity price error warning in:\n%s", out)
	}

	noErr := `{"generated":"2026-11-30T15:00:00+08:00","last30":{"replies":1},"costs":{"prices":{"source":"official","error":null}},"limits":[],"others":[]}`
	code, out = runCheck(noErr)
	if code != 0 || strings.Contains(out, "牌價更新失敗") {
		t.Fatalf("unexpected price warning: code=%d out=%q", code, out)
	}
}
