package main

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanCacheParityAndInvalidation(t *testing.T) {
	now := othersNow(t)
	tmp := t.TempDir()
	e := env{now: now, home: filepath.Join(tmp, "home"), state: filepath.Join(tmp, "state"), widget: filepath.Join(tmp, "widget"), days: 90}
	proj := filepath.Join(e.home, ".claude/projects/proj-a")
	agyMain := filepath.Join(e.home, ".gemini/antigravity-cli/brain/conv-1/.system_generated/logs")
	agyFork := filepath.Join(e.home, ".gemini/antigravity-cli/brain/conv-2/.system_generated/logs")
	bin := filepath.Join(e.home, ".local/bin")
	for _, d := range []string{proj, agyMain, agyFork, bin, e.state, e.widget} {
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

	// Seed Gemini long-prompt price cache so >200k tier is exercised.
	geminiCache := `{"fetched":"` + now.Format(secondsLayout) + `","source":"test","prices":{"gemini-3.1-pro-preview":[2,2,2,0.2,12]},"long":{"gemini-3.1-pro-preview":[4,4,4,0.4,18]},"long_threshold":200000,"error":null}`
	if err := os.WriteFile(filepath.Join(e.state, "gemini-prices.json"), []byte(geminiCache), 0o644); err != nil {
		t.Fatal(err)
	}

	// Claude file 1: streaming duplicate + 1h/5m write + Haiku long prompt (>100k).
	c1Path := filepath.Join(proj, "a.jsonl")
	c1 := strings.Join([]string{
		`{"type":"assistant","timestamp":"2026-11-30T03:00:00Z","requestId":"r1","message":{"id":"m1","model":"claude-sonnet-4-6","usage":{"input_tokens":1000,"output_tokens":500,"cache_creation_input_tokens":2000,"cache_read_input_tokens":4000,"cache_creation":{"ephemeral_1h_input_tokens":1000,"ephemeral_5m_input_tokens":1000}}}}`,
		`{"type":"assistant","timestamp":"2026-11-30T03:00:01Z","requestId":"r1","message":{"id":"m1","model":"claude-sonnet-4-6","usage":{"input_tokens":9999,"output_tokens":9999}}}`,
		`{"type":"assistant","timestamp":"2026-11-30T03:10:00Z","requestId":"r2","message":{"id":"m2","model":"claude-haiku-5-5","usage":{"input_tokens":120000,"output_tokens":1000,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}`,
		"",
	}, "\n")
	if err := os.WriteFile(c1Path, []byte(c1), 0o644); err != nil {
		t.Fatal(err)
	}
	// Claude file 2: cross-file duplicate of (m1, r1) plus unique reply.
	c2Path := filepath.Join(proj, "b.jsonl")
	c2 := strings.Join([]string{
		`{"type":"assistant","timestamp":"2026-11-30T03:00:00Z","requestId":"r1","message":{"id":"m1","model":"claude-sonnet-4-6","usage":{"input_tokens":1000,"output_tokens":500,"cache_creation_input_tokens":2000,"cache_read_input_tokens":4000}}}`,
		`{"type":"assistant","timestamp":"2026-11-30T04:00:00Z","requestId":"r3","message":{"id":"m3","model":"claude-sonnet-4-6","usage":{"input_tokens":500,"output_tokens":200,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}`,
		"",
	}, "\n")
	if err := os.WriteFile(c2Path, []byte(c2), 0o644); err != nil {
		t.Fatal(err)
	}

	// Antigravity files: >200k prompt + /fork duplicate.
	a1Path := filepath.Join(agyMain, "transcript.jsonl")
	a1 := `{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T03:00:00Z","model":"gemini-3.1-pro-preview","input_tokens":200000,"output_tokens":10000,"cache_read_tokens":50000}` + "\n"
	a2Path := filepath.Join(agyFork, "transcript.jsonl")
	a2 := strings.Join([]string{
		`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T03:00:00Z","model":"gemini-3.1-pro-preview","input_tokens":200000,"output_tokens":10000,"cache_read_tokens":50000}`,
		`{"step_index":2,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T03:05:00Z","model":"gemini-4-neon-xhigh","input_tokens":1000,"output_tokens":500,"cache_read_tokens":0}`,
		"",
	}, "\n")
	if err := os.WriteFile(a1Path, []byte(a1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a2Path, []byte(a2), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Cold export populates scan-cache.gob.
	if err := export(e); err != nil {
		t.Fatal(err)
	}
	cachePath := filepath.Join(e.state, "scan-cache.gob")
	cacheInfo1, err := os.Stat(cachePath)
	if err != nil {
		t.Fatalf("expected scan-cache.gob: %v", err)
	}
	wantJSON := read(t, filepath.Join(e.widget, "ai-usage.json"))
	wantCSV := read(t, filepath.Join(e.state, "usage-daily.csv"))
	wantAgyCSV := read(t, filepath.Join(e.state, "antigravity-daily.csv"))

	// 2. Warm export matches cold output byte-for-byte and does not rewrite scan-cache.gob.
	if err := export(e); err != nil {
		t.Fatal(err)
	}
	cacheInfo2, err := os.Stat(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	if !cacheInfo1.ModTime().Equal(cacheInfo2.ModTime()) {
		t.Errorf("scan-cache.gob rewritten on zero-change warm export")
	}
	if !bytes.Equal(read(t, filepath.Join(e.widget, "ai-usage.json")), wantJSON) {
		t.Fatalf("warm ai-usage.json differs from cold")
	}
	if !bytes.Equal(read(t, filepath.Join(e.state, "usage-daily.csv")), wantCSV) {
		t.Fatalf("warm usage-daily.csv differs from cold")
	}
	if !bytes.Equal(read(t, filepath.Join(e.state, "antigravity-daily.csv")), wantAgyCSV) {
		t.Fatalf("warm antigravity-daily.csv differs from cold")
	}

	// Verify hit/miss counters directly via scanCache.
	sc := loadScanCache(e.state)
	s := newScan(e, loadPrices(e))
	for _, p := range transcripts(s.root) {
		if err := s.file(p, sc); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := exportAntigravityWithCache(e, loadPrices(e), sc); err != nil {
		t.Fatal(err)
	}
	if sc.claudeHits != 2 || sc.claudeMiss != 0 || sc.agyHits != 2 || sc.agyMiss != 0 {
		t.Fatalf("unexpected hit/miss counts: claude %d/%d agy %d/%d", sc.claudeHits, sc.claudeMiss, sc.agyHits, sc.agyMiss)
	}

	// 3. Append a reply to c2Path and a2Path: only modified files miss cache.
	if err := os.WriteFile(c2Path, []byte(c2+`{"type":"assistant","timestamp":"2026-11-30T05:00:00Z","requestId":"r4","message":{"id":"m4","model":"claude-sonnet-4-6","usage":{"input_tokens":300,"output_tokens":100,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a2Path, []byte(a2+`{"step_index":3,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T05:05:00Z","model":"gemini-4-neon-xhigh","input_tokens":200,"output_tokens":50,"cache_read_tokens":0}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sc = loadScanCache(e.state)
	s = newScan(e, loadPrices(e))
	for _, p := range transcripts(s.root) {
		if err := s.file(p, sc); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := exportAntigravityWithCache(e, loadPrices(e), sc); err != nil {
		t.Fatal(err)
	}
	sc.save()
	if sc.claudeHits != 1 || sc.claudeMiss != 1 || sc.agyHits != 1 || sc.agyMiss != 1 {
		t.Fatalf("after append: claude %d/%d agy %d/%d, want 1/1 and 1/1", sc.claudeHits, sc.claudeMiss, sc.agyHits, sc.agyMiss)
	}
	if len(s.seen) != 4 {
		t.Fatalf("replies seen = %d, want 4", len(s.seen))
	}

	// 4. Deleting c2Path prunes it from scan-cache.gob while ledger keeps totals.
	if err := os.Remove(c2Path); err != nil {
		t.Fatal(err)
	}
	if err := export(e); err != nil {
		t.Fatal(err)
	}
	scAfterDelete := loadScanCache(e.state)
	if len(scAfterDelete.prev.Claude) != 1 {
		t.Fatalf("expected 1 cached Claude file after deletion, got %d", len(scAfterDelete.prev.Claude))
	}

	// 5. Corrupt and mismatched-version scan-cache.gob files recover cleanly.
	if err := os.WriteFile(cachePath, []byte("not-a-gob"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := export(e); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_ = gob.NewEncoder(&buf).Encode(scanCacheData{Version: 999})
	if err := os.WriteFile(cachePath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := export(e); err != nil {
		t.Fatal(err)
	}
	if scRecovered := loadScanCache(e.state); len(scRecovered.prev.Claude) != 1 || len(scRecovered.prev.Agy) != 2 {
		t.Fatalf("unexpected recovered cache: claude=%d agy=%d", len(scRecovered.prev.Claude), len(scRecovered.prev.Agy))
	}
}
