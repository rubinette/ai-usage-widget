package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseUsageAndResetTime(t *testing.T) {
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	origLocal := time.Local
	time.Local = taipei
	defer func() { time.Local = origLocal }()

	now := time.Date(2026, 11, 30, 15, 4, 5, 0, taipei)
	out := "" +
		"Current session: 65% used · resets 5:40pm (Asia/Taipei)\n" +
		"Current week (all models): 15% used · resets Dec 6 at 12am (Asia/Taipei)\n" +
		"Current week (Fable): 1% used · resets 4\u202fpm (Asia/Taipei)\n" +
		"Current week (Spaced): 2% used · resets 4 pm (Asia/Taipei)\n" +
		"Current week (DatedNBSP): 3% used · resets Dec 5 at 3:30\u202fpm (Asia/Taipei)\n" +
		"Current week (UTC): 4% used · resets 9:00am (UTC)\n" +
		"Current week (LA): 5% used · resets Dec 1 at 1am (America/Los_Angeles)\n" +
		"Current week (DecJan): 6% used · resets Jan 5 at 9am (Asia/Taipei)\n" +
		"Current week (PastToday): 7% used · resets 2pm (Asia/Taipei)\n" +
		"Current week (BadText): 8% used · resets in about 3 hours\n"

	limits := parseUsage(out, now)
	if len(limits) != 10 {
		t.Fatalf("expected 10 limits, got %d", len(limits))
	}
	byLabel := map[string]limit{}
	for _, x := range limits {
		byLabel[x.Label] = x
	}

	assertReset := func(label, want string) {
		t.Helper()
		x, ok := byLabel[label]
		if !ok {
			t.Fatalf("missing label %q", label)
		}
		if want == "" {
			if x.Resets != nil {
				t.Fatalf("%s: want nil reset, got %s", label, *x.Resets)
			}
			return
		}
		if x.Resets == nil || *x.Resets != want {
			got := "<nil>"
			if x.Resets != nil {
				got = *x.Resets
			}
			t.Fatalf("%s: want %s, got %s", label, want, got)
		}
	}

	assertReset("5 小時", "2026-11-30T17:40+08:00")
	assertReset("每週", "2026-12-06T00:00+08:00")
	assertReset("每週 Fable", "2026-11-30T16:00+08:00")
	assertReset("每週 Spaced", "2026-11-30T16:00+08:00")
	assertReset("每週 DatedNBSP", "2026-12-05T15:30+08:00")
	assertReset("每週 UTC", "2026-11-30T17:00+08:00")      // 09:00 UTC = 17:00 Taipei
	assertReset("每週 LA", "2026-12-01T17:00+08:00")       // Dec 1 01:00 PST (-08:00) = Dec 1 17:00 +08:00
	assertReset("每週 DecJan", "2027-01-05T09:00+08:00")   // Dec -> Jan rolls year forward
	assertReset("每週 PastToday", "2026-12-01T14:00+08:00") // 2pm < 15:04 rolls to tomorrow
	assertReset("每週 BadText", "")
}

func TestResetTimeJanBackwardRollover(t *testing.T) {
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	origLocal := time.Local
	time.Local = taipei
	defer func() { time.Local = origLocal }()

	janNow := time.Date(2027, 1, 1, 0, 5, 0, 0, taipei)
	got := resetTime("Dec 31 at 11:59pm", "Asia/Taipei", janNow)
	if got == nil || *got != "2026-12-31T23:59+08:00" {
		t.Fatalf("Jan 1 backward rollover failed: got %v", got)
	}
}

func TestPlanLimitsUsesFnmPathAndParsesNonZeroExit(t *testing.T) {
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	origLocal := time.Local
	time.Local = taipei
	defer func() { time.Local = origLocal }()

	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	fnmDir := filepath.Join(home, ".local/share/fnm/aliases/default/bin")
	if err := os.MkdirAll(fnmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Helper tool in fnmDir confirms PATH from cliDirs reaches child script.
	helper := filepath.Join(fnmDir, "fake-node")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\necho 'Current session: 22% used · resets 4\u202fpm (Asia/Taipei)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(fnmDir, "claude")
	if err := os.WriteFile(claude, []byte("#!/bin/sh\nfake-node\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/usr/bin:/bin")

	e := env{
		home: home,
		now:  time.Date(2026, 11, 30, 15, 0, 0, 0, taipei),
	}
	limits := planLimits(e)
	if len(limits) != 1 || limits[0].Percent != 22 || limits[0].Resets == nil || *limits[0].Resets != "2026-11-30T16:00+08:00" {
		t.Fatalf("unexpected limits from fake claude: %+v", limits)
	}
}
