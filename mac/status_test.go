package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunStatusModesAndEdgeCases(t *testing.T) {
	now := othersNow(t) // 2026-11-30 15:04:05 +08:00
	dir := t.TempDir()

	// Fresh multi-provider fixture:
	// - Claude 5h: 70% used, resets in 1h (<4h left => 4h used of 5h => pace = 70/4*5 = 88%, no warning; let's make 5h 60% with 3h left (2h used) => pace 150% -> warning!)
	// - Claude weekly: 90% used, reset already passed -> effective 0%, "已重置"
	// - ChatGPT plus: 20% / 40%
	// - Antigravity Gemini: empty limits -> "這次沒讀到額度"
	freshPath := filepath.Join(dir, "fresh.json")
	fresh := `{
		"generated": "2026-11-30T15:00:05+08:00",
		"range": ["2026-11-01", "2026-11-30"],
		"last30": {"total": 25000000, "actual": 1200000},
		"today": {"total": 500000},
		"lifetime": 80000000,
		"streak": 7,
		"cost_usd": 120,
		"cost_nocache_usd": 400,
		"limits": [
			{"label": "5 小時", "percent": 60, "resets": "2026-11-30T18:04+08:00"},
			{"label": "每週", "percent": 90, "resets": "2026-11-30T14:00+08:00"},
			{"label": "每週 Fable", "percent": 15, "resets": "2026-12-03T18:00+08:00"}
		],
		"others": [
			{"name": "ChatGPT", "models": null, "plan": "plus", "limits": [
				{"label": "5 小時", "percent": 20, "resets": "2026-11-30T17:04+08:00"},
				{"label": "每週", "percent": 40, "resets": "2026-12-04T15:00+08:00"}
			]},
			{"name": "Antigravity", "models": "Gemini", "plan": null, "limits": []}
		],
		"codex": null,
		"antigravity": null
	}`
	if err := os.WriteFile(freshPath, []byte(fresh), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := runStatusTo([]string{freshPath}, now, &out, &errBuf)
	if code != 0 {
		t.Fatalf("status exit=%d, stderr=%s", code, errBuf.String())
	}
	got := out.String()
	for _, want := range []string{
		"AI 用量狀態  4 分鐘前（11/30 15:00）",
		"Claude",
		"60% ██████░░░░  還有 3h 0m（18:04）  ⚠ 照這速度約 150%",
		"0% ░░░░░░░░░░  已重置",
		"每週 Fable",
		"ChatGPT Plus",
		"Antigravity・Gemini",
		"這次沒讀到額度",
		"估價 $120（省 $280）",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("default output missing %q\nfull output:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Codex") || strings.Contains(got, "Antigravity ") {
		t.Errorf("unexpected usage row when codex/antigravity are nil:\n%s", got)
	}

	// Compact mode.
	out.Reset()
	errBuf.Reset()
	code = runStatusTo([]string{"--compact", freshPath}, now, &out, &errBuf)
	if code != 0 {
		t.Fatalf("compact exit=%d, stderr=%s", code, errBuf.String())
	}
	if got := strings.TrimSpace(out.String()); got != "Claude 60%/0% · ChatGPT 20%/40%" {
		t.Errorf("compact = %q, want %q", got, "Claude 60%/0% · ChatGPT 20%/40%")
	}

	// JSON mode.
	out.Reset()
	errBuf.Reset()
	code = runStatusTo([]string{"--json", freshPath}, now, &out, &errBuf)
	if code != 0 {
		t.Fatalf("json exit=%d, stderr=%s", code, errBuf.String())
	}
	var rep statusJSONReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if rep.AgeMinutes != 4 || rep.Stale || len(rep.Pools) != 3 || len(rep.Usage) != 1 {
		t.Fatalf("unexpected json summary: %+v", rep)
	}
	if rep.Pools[0].Limits[0].PacePercent == nil || *rep.Pools[0].Limits[0].PacePercent != 150 {
		t.Fatalf("expected Claude 5h pace 150, got %+v", rep.Pools[0].Limits[0])
	}
	if rep.Pools[0].Limits[1].EffectivePercent != 0 || rep.Pools[0].Limits[1].ResetText != "已重置" {
		t.Fatalf("expected expired weekly reset to 0%%/已重置, got %+v", rep.Pools[0].Limits[1])
	}

	// Stale data (> 90 min).
	stalePath := filepath.Join(dir, "stale.json")
	stale := strings.Replace(fresh, "2026-11-30T15:00:05+08:00", "2026-11-30T13:00:05+08:00", 1)
	if err := os.WriteFile(stalePath, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := runStatusTo([]string{"--compact", stalePath}, now, &out, &errBuf); code != 0 || !strings.HasPrefix(out.String(), "[舊] ") {
		t.Fatalf("stale compact code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := runStatusTo([]string{stalePath}, now, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "⚠ 資料已超過 90 分鐘未更新") {
		t.Fatalf("stale full code=%d out=%q", code, out.String())
	}

	// Error cases.
	out.Reset()
	errBuf.Reset()
	if code := runStatusTo([]string{"--bogus"}, now, &out, &errBuf); code != 2 {
		t.Errorf("unknown flag exit=%d, want 2", code)
	}
	out.Reset()
	errBuf.Reset()
	if code := runStatusTo([]string{"--compact", "--json", freshPath}, now, &out, &errBuf); code != 2 {
		t.Errorf("conflicting flags exit=%d, want 2", code)
	}
	out.Reset()
	errBuf.Reset()
	if code := runStatusTo([]string{filepath.Join(dir, "missing.json")}, now, &out, &errBuf); code != 1 {
		t.Errorf("missing file exit=%d, want 1", code)
	}
}

func TestRunStatusOnSampleFixture(t *testing.T) {
	sample := filepath.Join("..", "tools", "preview", "sample.json")
	now, _ := time.Parse(time.RFC3339, "2026-11-27T01:25:00+08:00")
	var out, errBuf bytes.Buffer
	code := runStatusTo([]string{sample}, now, &out, &errBuf)
	if code != 0 {
		t.Fatalf("sample status exit=%d stderr=%s", code, errBuf.String())
	}
	got := out.String()
	for _, want := range []string{"Claude", "ChatGPT Plus", "Antigravity・Gemini", "Antigravity・Claude/GPT", "Codex", "Antigravity", "未使用", "合計", "近 30 天估價 $3685（省 $40583）"} {
		if !strings.Contains(got, want) {
			t.Errorf("sample output missing %q\n%s", want, got)
		}
	}
}

func TestRunStatusProviderFiltersAndTotals(t *testing.T) {
	sample := filepath.Join("..", "tools", "preview", "sample.json")
	now, _ := time.Parse(time.RFC3339, "2026-11-27T01:25:00+08:00")

	var out, errBuf bytes.Buffer
	if code := runStatusTo([]string{"-p", "claude", "--compact", sample}, now, &out, &errBuf); code != 0 {
		t.Fatalf("claude compact exit=%d stderr=%s", code, errBuf.String())
	}
	if got := strings.TrimSpace(out.String()); got != "Claude 42%/31%" {
		t.Errorf("claude compact = %q, want %q", got, "Claude 42%/31%")
	}

	out.Reset()
	errBuf.Reset()
	if code := runStatusTo([]string{"--provider", "codex", sample}, now, &out, &errBuf); code != 0 {
		t.Fatalf("codex full exit=%d stderr=%s", code, errBuf.String())
	}
	got := out.String()
	if !strings.Contains(got, "ChatGPT Plus") || !strings.Contains(got, "Codex") || strings.Contains(got, "Claude") || strings.Contains(got, "合計") {
		t.Errorf("unexpected codex filtered output:\n%s", got)
	}

	out.Reset()
	errBuf.Reset()
	if code := runStatusTo([]string{"--provider=agy", "--json", sample}, now, &out, &errBuf); code != 0 {
		t.Fatalf("agy json exit=%d stderr=%s", code, errBuf.String())
	}
	var rep statusJSONReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid agy json: %v", err)
	}
	if len(rep.Pools) != 2 || rep.Pools[0].Name != "Antigravity" || len(rep.Usage) != 1 || rep.Usage[0].Provider != "Antigravity" || rep.TotalCostUSD != nil {
		t.Fatalf("unexpected filtered agy json: %+v", rep)
	}

	// Unfiltered JSON includes combined totals.
	out.Reset()
	if code := runStatusTo([]string{"--json", sample}, now, &out, &errBuf); code != 0 {
		t.Fatalf("unfiltered json exit=%d", code)
	}
	var fullRep statusJSONReport
	if err := json.Unmarshal(out.Bytes(), &fullRep); err != nil {
		t.Fatal(err)
	}
	if fullRep.TotalCostUSD == nil || *fullRep.TotalCostUSD != 3685.09 || fullRep.TotalCacheSavedUSD == nil || *fullRep.TotalCacheSavedUSD != 40583.48 {
		t.Fatalf("unexpected combined totals: cost=%v saved=%v", fullRep.TotalCostUSD, fullRep.TotalCacheSavedUSD)
	}

	// Invalid provider exits 2.
	out.Reset()
	errBuf.Reset()
	if code := runStatusTo([]string{"--provider", "foo", sample}, now, &out, &errBuf); code != 2 {
		t.Errorf("invalid provider exit=%d, want 2", code)
	}
}

func TestDisplayWidthAndAlignment(t *testing.T) {
	if displayWidth("合計") != 4 || displayWidth("Claude") != 6 || displayWidth("Antigravity・Gemini") != 19 {
		t.Fatalf("unexpected displayWidth values")
	}
	sample := filepath.Join("..", "tools", "preview", "sample.json")
	now, _ := time.Parse(time.RFC3339, "2026-11-27T01:25:00+08:00")
	var out, errBuf bytes.Buffer
	if code := runStatusTo([]string{sample}, now, &out, &errBuf); code != 0 {
		t.Fatalf("status exit=%d", code)
	}
	colPos := func(prefix, token string) int {
		for _, line := range strings.Split(out.String(), "\n") {
			if strings.HasPrefix(line, prefix) && strings.Contains(line, token) {
				return displayWidth(line[:strings.Index(line, token)])
			}
		}
		t.Fatalf("missing line starting with %q containing %q", prefix, token)
		return -1
	}
	cClaude := colPos("  Claude ", "150.9 億")
	cCodex := colPos("  Codex ", "4.3 億")
	cAgy := colPos("  Antigravity ", "5.3 億")
	cTotal := colPos("  合計 ", "近 30 天估價")
	if cClaude != cCodex || cClaude != cAgy || cClaude != cTotal {
		t.Fatalf("misaligned column display widths: claude=%d codex=%d agy=%d total=%d\n%s",
			cClaude, cCodex, cAgy, cTotal, out.String())
	}
}

func TestRunStatusWatch(t *testing.T) {
	sample := filepath.Join("..", "tools", "preview", "sample.json")
	now, _ := time.Parse(time.RFC3339, "2026-11-27T01:25:00+08:00")
	var out, errBuf bytes.Buffer
	if code := runStatusTo([]string{"--watch=0", sample}, now, &out, &errBuf); code != 2 {
		t.Errorf("--watch=0 exit=%d, want 2", code)
	}
	if code := runStatusTo([]string{"-w", "0", sample}, now, &out, &errBuf); code != 2 {
		t.Errorf("-w 0 exit=%d, want 2", code)
	}
	if code := runStatusTo([]string{"--watch", "--json", sample}, now, &out, &errBuf); code != 2 {
		t.Errorf("--watch --json exit=%d, want 2", code)
	}

	// First read error exits 1 immediately.
	out.Reset()
	errBuf.Reset()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tick := make(chan time.Time)
	code := watchLoop(ctx, now, tick, func(time.Time) (string, error) {
		return "", errors.New("boom")
	}, &out, &errBuf, false, "")
	if code != 1 || !strings.Contains(errBuf.String(), "boom") {
		t.Fatalf("first read error: code=%d err=%q", code, errBuf.String())
	}

	// Successful loop across 2 ticks + transient error recovery + cancel exits 0.
	out.Reset()
	errBuf.Reset()
	calls := 0
	done := make(chan int, 1)
	go func() {
		done <- watchLoop(ctx, now, tick, func(ts time.Time) (string, error) {
			calls++
			if calls == 2 {
				return "", errors.New("transient")
			}
			return "frame " + ts.Format("15:04:05") + "\n", nil
		}, &out, &errBuf, false, "footer")
	}()
	tick <- now.Add(5 * time.Second)
	tick <- now.Add(10 * time.Second)
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("watchLoop exit=%d, want 0", code)
	}
	if !strings.Contains(out.String(), "frame 01:25:00\nfooter\n") || !strings.Contains(out.String(), "frame 01:25:10\n") || !strings.Contains(errBuf.String(), "transient") {
		t.Fatalf("unexpected watchLoop output:\nout=%q\nerr=%q", out.String(), errBuf.String())
	}
}

func TestStatusPaceAtAnchorWeeklyAndCacheBadge(t *testing.T) {
	now := othersNow(t) // 2026-11-30T15:04:05+08:00
	if windowHours("每週 Sonnet only") != 168 {
		t.Fatalf("windowHours('每週 Sonnet only') = %v", windowHours("每週 Sonnet only"))
	}
	if got := titlePlan("組織"); got != "組織" {
		t.Fatalf("titlePlan non-ASCII = %q", got)
	}

	// Weekly 2% warmup (3.36h) suppresses early 1% spike at 0.5h used.
	earlyWeek := limit{Label: "每週", Percent: 1, At: "2026-11-30T15:00+08:00", Resets: ptr("2026-12-07T14:30+08:00")}
	if p, ok := pacePercent(earlyWeek, now); ok {
		t.Fatalf("expected early weekly pace to be suppressed, got %d%%", p)
	}

	// Pace anchored on x.At: Mac slept 2h after snapshot, reset is in 4h from x.At (1h used of 5h -> 150%).
	dir := t.TempDir()
	cachedPath := filepath.Join(dir, "cached.json")
	doc := `{
		"generated": "2026-11-30T15:00:05+08:00",
		"range": ["2026-11-01", "2026-11-30"],
		"limits": [{"label": "5 小時", "percent": 30, "at": "2026-11-30T14:00+08:00", "resets": "2026-11-30T18:00+08:00"}],
		"others": []
	}`
	if err := os.WriteFile(cachedPath, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	if code := runStatusTo([]string{cachedPath}, now, &out, &errBuf); code != 0 {
		t.Fatalf("status exit=%d", code)
	}
	if !strings.Contains(out.String(), "⚠ 照這速度約 150%") || !strings.Contains(out.String(), "（快取 60 分鐘前）") {
		t.Fatalf("expected anchored 150%% pace and cache badge in output:\n%s", out.String())
	}
	out.Reset()
	if code := runStatusTo([]string{"--json", cachedPath}, now, &out, &errBuf); code != 0 {
		t.Fatalf("json exit=%d", code)
	}
	var rep statusJSONReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Pools[0].CachedMinutes != 60 || rep.Pools[0].Limits[0].PacePercent == nil || *rep.Pools[0].Limits[0].PacePercent != 150 {
		t.Fatalf("unexpected cached json report: %+v", rep.Pools[0])
	}
}
