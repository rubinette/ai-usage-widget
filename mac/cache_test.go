package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestApplyLastGoodCacheLifecycle(t *testing.T) {
	now := othersNow(t) // 2026-11-30 15:04:05 +08:00
	home := t.TempDir()
	state := t.TempDir()
	bin := filepath.Join(home, ".local/bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", "/usr/bin:/bin")
	e := env{now: now, home: home, state: state}

	stamp := now.Format(minuteLayout)
	reset := now.Add(2 * time.Hour).Format(minuteLayout)
	wantLimits := []limit{{Label: "5 小時", Percent: 35, Resets: &reset, Source: "cli", At: stamp}}
	wantOthers := []otherPlan{
		{Name: "ChatGPT", Plan: ptr("plus"), Limits: []limit{{Label: "5 小時", Percent: 12, Resets: &reset, Source: "cli", At: stamp}}},
		{Name: "Antigravity", Models: ptr("Gemini"), Limits: []limit{{Label: "5 小時", Percent: 24, Resets: &reset, Source: "cli", At: stamp}}},
		{Name: "Antigravity", Models: ptr("Claude/GPT"), Limits: []limit{{Label: "5 小時", Percent: 0, Source: "cli", At: stamp}}},
	}
	life := int64(999)
	wantCodex := &codexUsage{Daily: [][2]any{{"2026-11-29", float64(500)}}, Lifetime: &life}

	// 1. Healthy export populates last-good.json.
	gotL, gotO, gotC := applyLastGood(e, wantLimits, wantOthers, wantCodex)
	if len(gotL) != 1 || len(gotO) != 3 || gotC == nil || *gotC.Lifetime != 999 {
		t.Fatalf("healthy pass mismatch: limits=%+v others=%+v codex=%+v", gotL, gotO, gotC)
	}
	if _, err := os.Stat(filepath.Join(state, "last-good.json")); err != nil {
		t.Fatalf("expected last-good.json to be written: %v", err)
	}

	// 2. Transient failure 20m later preserves cached values and original At timestamp.
	e20 := env{now: now.Add(20 * time.Minute), home: home, state: state}
	failedOthers := []otherPlan{
		{Name: "ChatGPT", Limits: []limit{}},
		{Name: "Antigravity", Limits: []limit{}},
	}
	gotL, gotO, gotC = applyLastGood(e20, []limit{}, failedOthers, nil)
	if len(gotL) != 1 || gotL[0].Percent != 35 || gotL[0].At != stamp {
		t.Fatalf("expected cached Claude limits, got %+v", gotL)
	}
	if len(gotO) != 3 || gotO[0].Name != "ChatGPT" || gotO[0].Limits[0].Percent != 12 || gotO[1].Limits[0].Percent != 24 {
		t.Fatalf("expected cached others, got %+v", gotO)
	}
	if gotC == nil || *gotC.Lifetime != 999 {
		t.Fatalf("expected cached codex usage, got %+v", gotC)
	}

	// 3. Partial failure 30m later: Claude & Antigravity succeed while ChatGPT/Codex fail.
	e30 := env{now: now.Add(30 * time.Minute), home: home, state: state}
	stamp30 := e30.now.Format(minuteLayout)
	newClaude := []limit{{Label: "5 小時", Percent: 50, Resets: &reset, Source: "cli", At: stamp30}}
	partialOthers := []otherPlan{
		{Name: "ChatGPT", Limits: []limit{}},
		{Name: "Antigravity", Models: ptr("Gemini"), Limits: []limit{{Label: "5 小時", Percent: 40, Resets: &reset, Source: "cli", At: stamp30}}},
	}
	gotL, gotO, gotC = applyLastGood(e30, newClaude, partialOthers, nil)
	if len(gotL) != 1 || gotL[0].Percent != 50 {
		t.Fatalf("expected refreshed Claude limits, got %+v", gotL)
	}
	if len(gotO) != 2 || gotO[0].Limits[0].Percent != 12 || gotO[1].Limits[0].Percent != 40 {
		t.Fatalf("expected cached ChatGPT (12%%) + refreshed Antigravity (40%%), got %+v", gotO)
	}
	if gotC == nil || *gotC.Lifetime != 999 {
		t.Fatalf("expected cached codex usage on partial failure, got %+v", gotC)
	}

	// 4. Uninstalled CLIs (absent from others and no claude binary) are not resurrected.
	if err := os.Remove(filepath.Join(bin, "claude")); err != nil {
		t.Fatal(err)
	}
	gotL, gotO, gotC = applyLastGood(e30, []limit{}, []otherPlan{}, nil)
	if len(gotL) != 0 || len(gotO) != 0 || gotC != nil {
		t.Fatalf("expected uninstalled CLIs not to resurrect, got limits=%+v others=%+v codex=%+v", gotL, gotO, gotC)
	}

	// 5. Cache expires after 61 minutes.
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Re-seed cache at now, then query at +61m.
	applyLastGood(e, wantLimits, wantOthers, wantCodex)
	e61 := env{now: now.Add(61 * time.Minute), home: home, state: state}
	gotL, gotO, gotC = applyLastGood(e61, []limit{}, failedOthers, nil)
	if len(gotL) != 0 || len(gotO) != 2 || len(gotO[0].Limits) != 0 || len(gotO[1].Limits) != 0 || gotC != nil {
		t.Fatalf("expected expired cache to fall back to empty, got limits=%+v others=%+v codex=%+v", gotL, gotO, gotC)
	}
}
