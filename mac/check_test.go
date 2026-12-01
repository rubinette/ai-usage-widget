package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func captureCheck(path string, now time.Time) (int, string) {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	code := check(path, now)
	_ = w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return code, buf.String()
}

func TestCheckEdgeCasesAndCachedLimits(t *testing.T) {
	dir := t.TempDir()
	now, _ := time.Parse(time.RFC3339, "2026-11-30T15:05:00+08:00")

	// Missing file -> exit 1
	if code, out := captureCheck(filepath.Join(dir, "missing.json"), now); code != 1 || !strings.Contains(out, "[!!] 讀不到小工具資料") {
		t.Fatalf("missing file: code=%d out=%q", code, out)
	}

	// Corrupt JSON -> exit 1
	corrupt := filepath.Join(dir, "corrupt.json")
	_ = os.WriteFile(corrupt, []byte("{bad"), 0o644)
	if code, out := captureCheck(corrupt, now); code != 1 || !strings.Contains(out, "[!!] 讀不到小工具資料") {
		t.Fatalf("corrupt json: code=%d out=%q", code, out)
	}

	// Invalid timestamp -> exit 1
	badTS := filepath.Join(dir, "badts.json")
	_ = os.WriteFile(badTS, []byte(`{"generated":"not-a-time"}`), 0o644)
	if code, out := captureCheck(badTS, now); code != 1 || !strings.Contains(out, "[!!] 讀不到小工具資料") {
		t.Fatalf("bad timestamp: code=%d out=%q", code, out)
	}

	// Stale (>= 12 min) -> exit 1 with [!!]
	stale := filepath.Join(dir, "stale.json")
	_ = os.WriteFile(stale, []byte(`{"generated":"2026-11-30T14:50:00+08:00","last30":{"replies":4},"limits":[],"others":[]}`), 0o644)
	if code, out := captureCheck(stale, now); code != 1 || !strings.Contains(out, "[!!] 小工具資料 ai-usage.json：15 分鐘前更新") {
		t.Fatalf("stale: code=%d out=%q", code, out)
	}

	// Future generated timestamp (clock skew) clamps age to 0, cached last-good limits surface [--]
	skewed := filepath.Join(dir, "skewed.json")
	_ = os.WriteFile(skewed, []byte(`{
		"generated": "2026-11-30T15:10:00+08:00",
		"last30": {"replies": 10},
		"limits": [{"label": "5 小時", "percent": 30, "at": "2026-11-30T14:30+08:00"}],
		"others": [
			{"name": "ChatGPT", "limits": [{"label": "5 小時", "percent": 15, "at": "2026-11-30T14:40+08:00"}]},
			{"name": "Antigravity", "models": "Gemini", "limits": []}
		],
		"codex": {"daily": [["2026-11-29", 150000000]]},
		"antigravity": {"last30": {"total": 25000, "actual": 12000}, "today": {"total": 500}, "daily": [["2026-11-29", 25000]], "costs": {"prices": {"source": "builtin"}}}
	}`), 0o644)
	code, out := captureCheck(skewed, now)
	if code != 0 {
		t.Fatalf("skewed fresh check code=%d out=%q", code, out)
	}
	for _, want := range []string{
		"[OK] 小工具資料 ai-usage.json：0 分鐘前更新（Claude 近 30 天 10 次回覆）",
		"[--] Claude 額度沿用 40 分鐘前的快取（上次查詢失敗）",
		"[--] ChatGPT 額度沿用 30 分鐘前的快取（上次查詢失敗）",
		"[--] Antigravity 這次沒讀到額度",
		"[OK] Codex 用量：近 30 天 1.5 億 token（統計到 11/29）",
		"[OK] Antigravity 用量：近 30 天 2 萬 token（實際 1 萬，今天 500）",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("check output missing %q\nfull output:\n%s", want, out)
		}
	}
}
