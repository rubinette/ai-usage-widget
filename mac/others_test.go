package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// othersNow is when the parser tests run: 2026-11-30 15:04:05 in Taipei, 07:04:05 UTC.
func othersNow(t *testing.T) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	time.Local = loc
	return time.Date(2026, 11, 30, 15, 4, 5, 0, loc)
}

// brief shows plans as "<name>[・<models>][ <plan>]: <label> <percent>% <resets or ->, ..." joined by " / ", and
// checks the fields every limit has the same way.
func brief(t *testing.T, plans []otherPlan, now time.Time) string {
	t.Helper()
	var out []string
	for _, p := range plans {
		s := p.Name
		if p.Models != nil {
			s += "・" + *p.Models
		}
		if p.Plan != nil {
			s += " " + *p.Plan
		}
		var ls []string
		for _, x := range p.Limits {
			if x.Source != "cli" || x.At != now.Format(minuteLayout) || x.ResetsText != nil {
				t.Errorf("%s %s: source %q, at %q, resets_text %v", s, x.Label, x.Source, x.At, x.ResetsText)
			}
			r := "-"
			if x.Resets != nil {
				r = *x.Resets
			}
			ls = append(ls, fmt.Sprintf("%s %d%% %s", x.Label, x.Percent, r))
		}
		out = append(out, s+": "+strings.Join(ls, ", "))
	}
	return strings.Join(out, " / ")
}

func TestParseCodexLimits(t *testing.T) {
	now := othersNow(t)
	reply := func(rateLimits string) string { return `{"id":2,"result":{"rateLimits":` + rateLimits + `}}` }
	for _, c := range []struct{ name, in, want string }{
		{"plus plan",
			reply(`{"limitId":"codex","primary":{"usedPercent":7,"windowDurationMins":300,"resetsAt":1796028976},` +
				`"secondary":{"usedPercent":15,"windowDurationMins":10080,"resetsAt":1796291974},"planType":"plus"}`),
			"ChatGPT plus: 5 小時 7% 2026-11-30T16:56+08:00, 每週 15% 2026-12-03T17:59+08:00"},
		{"weekly window first",
			reply(`{"primary":{"usedPercent":15,"windowDurationMins":10080,"resetsAt":1796291974},` +
				`"secondary":{"usedPercent":7,"windowDurationMins":300,"resetsAt":1796028976},"planType":"pro"}`),
			"ChatGPT pro: 5 小時 7% 2026-11-30T16:56+08:00, 每週 15% 2026-12-03T17:59+08:00"},
		{"other window lengths",
			reply(`{"primary":{"usedPercent":1,"windowDurationMins":90,"resetsAt":1796028976},` +
				`"secondary":{"usedPercent":2,"windowDurationMins":4320,"resetsAt":1796291974},"planType":"plus"}`),
			"ChatGPT plus: 1.5 小時 1% 2026-11-30T16:56+08:00, 3 天 2% 2026-12-03T17:59+08:00"},
		{"whole hours and one day",
			reply(`{"primary":{"usedPercent":1,"windowDurationMins":120,"resetsAt":1796028976},` +
				`"secondary":{"usedPercent":2,"windowDurationMins":1440,"resetsAt":1796291974}}`),
			"ChatGPT: 2 小時 1% 2026-11-30T16:56+08:00, 1 天 2% 2026-12-03T17:59+08:00"},
		{"nothing used: no reset time",
			reply(`{"primary":{"usedPercent":0,"windowDurationMins":300,"resetsAt":1796039045},` +
				`"secondary":{"usedPercent":0,"windowDurationMins":10080,"resetsAt":1796291974},"planType":"plus"}`),
			"ChatGPT plus: 5 小時 0% -, 每週 0% -"},
		{"reset in 1970 or missing",
			reply(`{"primary":{"usedPercent":3,"windowDurationMins":300,"resetsAt":0},` +
				`"secondary":{"usedPercent":4,"windowDurationMins":10080,"resetsAt":null},"planType":"plus"}`),
			"ChatGPT plus: 5 小時 3% -, 每週 4% -"},
		{"fractional percent rounds",
			reply(`{"primary":{"usedPercent":7.6,"windowDurationMins":300,"resetsAt":1796028976},"secondary":null,"planType":"plus"}`),
			"ChatGPT plus: 5 小時 8% 2026-11-30T16:56+08:00"},
		{"null primary",
			reply(`{"primary":null,"secondary":{"usedPercent":15,"windowDurationMins":10080,"resetsAt":1796291974},"planType":"plus"}`),
			"ChatGPT plus: 每週 15% 2026-12-03T17:59+08:00"},
		{"window without a length is skipped",
			reply(`{"primary":{"usedPercent":9,"resetsAt":1796028976},"secondary":{"usedPercent":15,"windowDurationMins":10080,"resetsAt":1796291974}}`),
			"ChatGPT: 每週 15% 2026-12-03T17:59+08:00"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, err := parseCodexLimits([]byte(c.in), now)
			if err != nil {
				t.Fatal(err)
			}
			if got := brief(t, []otherPlan{p}, now); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
	for _, c := range []struct{ name, in string }{
		{"null primary and secondary", reply(`{"primary":null,"secondary":null,"planType":"plus"}`)},
		{"error reply", `{"error":{"code":-32600,"message":"Not initialized"},"id":2}`},
		{"no rateLimits", `{"id":2,"result":{}}`},
		{"percent of the wrong type", reply(`{"primary":{"usedPercent":"7","windowDurationMins":300,"resetsAt":1796028976}}`)},
		{"not JSON", `env: node: No such file or directory`},
		{"empty", ``},
	} {
		t.Run(c.name, func(t *testing.T) {
			if p, err := parseCodexLimits([]byte(c.in), now); err == nil {
				t.Errorf("got %s, want an error", brief(t, []otherPlan{p}, now))
			}
		})
	}
}

// usageBrief shows u as "<n> days <first>..<last>: <MM-DD> <tokens>, ... | <lifetime> <peak> <streak> <best_streak>",
// listing only the days with tokens and "-" for a null field, and checks that the days are consecutive and that no
// days encode as [].
func usageBrief(t *testing.T, u *codexUsage) string {
	t.Helper()
	if b, _ := json.Marshal(u.Daily); len(u.Daily) == 0 && string(b) != "[]" {
		t.Errorf("daily is %s in JSON, want []", b)
	}
	var used []string
	var prev time.Time
	for i, x := range u.Daily {
		date, _ := x[0].(string)
		day, err := time.Parse(dateLayout, date)
		if err != nil || i > 0 && day.Sub(prev) != 24*time.Hour {
			t.Errorf("daily[%d] = %v, after %s", i, x, prev.Format(dateLayout))
		}
		prev = day
		if n, _ := x[1].(int64); n != 0 {
			used = append(used, fmt.Sprintf("%s %d", date[5:], n))
		}
	}
	s := fmt.Sprintf("%d days", len(u.Daily))
	if len(u.Daily) > 0 {
		s += fmt.Sprintf(" %s..%s", u.Daily[0][0], u.Daily[len(u.Daily)-1][0])
	}
	s += ": " + strings.Join(used, ", ") + " |"
	for _, v := range []*int64{u.Lifetime, u.Peak, u.Streak, u.BestStreak} {
		if v == nil {
			s += " -"
		} else {
			s += fmt.Sprintf(" %d", *v)
		}
	}
	return s
}

func TestParseCodexUsage(t *testing.T) {
	now := othersNow(t)
	const summary = `"summary":{"lifetimeTokens":2562403928,"peakDailyTokens":141341971,"longestRunningTurnSec":8053,"currentStreakDays":62,"longestStreakDays":62}`
	reply := func(result string) string { return `{"id":3,"result":{` + result + `}}` }
	buckets := func(bs ...string) string {
		var out []string
		for i := 0; i < len(bs); i += 2 {
			out = append(out, `{"startDate":"`+bs[i]+`","tokens":`+bs[i+1]+`}`)
		}
		return `"dailyUsageBuckets":[` + strings.Join(out, ",") + `]`
	}
	for _, c := range []struct{ name, in, want string }{
		{"182 days ending at the newest bucket, days without use are 0",
			reply(summary + "," + buckets("2026-11-22", "1250000", "2026-11-23", "3400000", "2026-11-25", "870000", "2026-11-28", "2256427") +
				`,"threadUsage":null`),
			"182 days 2026-05-31..2026-11-28: 11-22 1250000, 11-23 3400000, 11-25 870000, 11-28 2256427 | 2562403928 141341971 62 62"},
		{"unsorted buckets",
			reply(summary + "," + buckets("2026-11-25", "870000", "2026-11-28", "2256427", "2026-11-22", "1250000", "2026-11-23", "3400000")),
			"182 days 2026-05-31..2026-11-28: 11-22 1250000, 11-23 3400000, 11-25 870000, 11-28 2256427 | 2562403928 141341971 62 62"},
		{"days before the half year are left out",
			reply(summary + "," + buckets("2026-02-03", "341162", "2026-05-30", "9", "2026-05-31", "10", "2026-11-28", "2256427")),
			"182 days 2026-05-31..2026-11-28: 05-31 10, 11-28 2256427 | 2562403928 141341971 62 62"},
		{"a day in two buckets adds up",
			reply(summary + "," + buckets("2026-11-28", "1000", "2026-11-28", "234")),
			"182 days 2026-05-31..2026-11-28: 11-28 1234 | 2562403928 141341971 62 62"},
		{"unreadable dates are skipped",
			reply(summary + "," + buckets("2026-11-29T00:00:00Z", "1", "11/29/2026", "2", "", "3", "2026-11-31", "4", "2026-11-20", "5")),
			"182 days 2026-05-31..2026-11-28: 11-20 5 | 2562403928 141341971 62 62"},
		{"no use since 11-20: the days after it are 0, up to two days before today (UTC)",
			reply(summary + "," + buckets("2026-11-02", "8", "2026-11-20", "5")),
			"182 days 2026-05-31..2026-11-28: 11-02 8, 11-20 5 | 2562403928 141341971 62 62"},
		{"a bucket newer than two days ago ends the series there",
			reply(summary + "," + buckets("2026-11-20", "5", "2026-11-29", "7")),
			"182 days 2026-06-01..2026-11-29: 11-20 5, 11-29 7 | 2562403928 141341971 62 62"},
		{"null summary fields",
			reply(`"summary":{"lifetimeTokens":null,"peakDailyTokens":7,"currentStreakDays":null},` + buckets("2026-11-28", "7")),
			"182 days 2026-05-31..2026-11-28: 11-28 7 | - 7 - -"},
		{"no summary", reply(buckets("2026-11-28", "7")), "182 days 2026-05-31..2026-11-28: 11-28 7 | - - - -"},
		{"null bucket list", reply(summary + `,"dailyUsageBuckets":null`), "0 days:  | 2562403928 141341971 62 62"},
		{"empty bucket list", reply(summary + `,"dailyUsageBuckets":[]`), "0 days:  | 2562403928 141341971 62 62"},
		{"no bucket list", reply(summary), "0 days:  | 2562403928 141341971 62 62"},
		{"only unreadable dates", reply(summary + "," + buckets("yesterday", "5")), "0 days:  | 2562403928 141341971 62 62"},
	} {
		t.Run(c.name, func(t *testing.T) {
			u, err := parseCodexUsage([]byte(c.in), now)
			if err != nil {
				t.Fatal(err)
			}
			if got := usageBrief(t, u); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
	for _, c := range []struct{ name, in string }{
		{"error reply: an older Codex", `{"error":{"code":-32601,"message":"unknown method account/usage/read"},"id":3}`},
		{"null result", `{"id":3,"result":null}`},
		{"no result", `{"id":3}`},
		{"tokens of the wrong type", reply(buckets("2026-11-28", `"7"`))},
		{"buckets not a list", reply(`"dailyUsageBuckets":{"startDate":"2026-11-28","tokens":7}`)},
		{"not JSON", `env: node: No such file or directory`},
		{"empty", ``},
	} {
		t.Run(c.name, func(t *testing.T) {
			if u, err := parseCodexUsage([]byte(c.in), now); err == nil {
				t.Errorf("got %s, want an error", usageBrief(t, u))
			}
		})
	}
}

// TestCodexSession: one app-server session answers both requests, in either order, and a failed read loses only its
// own part: the ChatGPT entry keeps its limits when the usage fails, and the usage is kept when the limits fail.
func TestCodexSession(t *testing.T) {
	now := othersNow(t)
	const (
		limits     = `echo '{"id":2,"result":{"rateLimits":{"primary":{"usedPercent":7,"windowDurationMins":300,"resetsAt":1796028976},"planType":"plus"}}}'`
		usage      = `echo '{"id":3,"result":{"summary":{"lifetimeTokens":5},"dailyUsageBuckets":[{"startDate":"2026-11-28","tokens":5}]}}'`
		withLimits = "ChatGPT plus: 5 小時 7% 2026-11-30T16:56+08:00"
		withUsage  = "182 days 2026-05-31..2026-11-28: 11-28 5 | 5 - - -"
	)
	for _, c := range []struct{ name, onLimits, onUsage, plan, usage string }{
		{"both", limits, usage, withLimits, withUsage},
		{"usage replied first", ":", usage + "; " + limits, withLimits, withUsage},
		{"older Codex without the usage method", limits,
			`echo '{"error":{"code":-32601,"message":"unknown method"},"id":3}'`, withLimits, "nil"},
		{"limits failed", `echo '{"error":{"code":-32603,"message":"not signed in"},"id":2}'`, usage, "ChatGPT: ", withUsage},
		{"exits after the limits", limits + "; exit 0", ":", withLimits, "nil"},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			bin := filepath.Join(home, ".local/bin")
			if err := os.MkdirAll(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			codex := "#!/bin/sh\nwhile IFS= read -r line; do\n  case \"$line\" in\n" +
				"  *account/rateLimits/read*) " + c.onLimits + " ;;\n" +
				"  *account/usage/read*) " + c.onUsage + " ;;\n  esac\ndone\n"
			for name, script := range map[string]string{"codex": codex, "agy": "#!/bin/sh\nexit 1\n"} { // agy: so the real one does not run
				if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			plans, u := otherPlans(env{home: home, now: now})
			if len(plans) != 2 || plans[1].Name != "Antigravity" {
				t.Fatalf("plans = %+v, want ChatGPT and Antigravity", plans)
			}
			if got := brief(t, plans[:1], now); got != c.plan {
				t.Errorf("plan  %s\nwant  %s", got, c.plan)
			}
			got := "nil"
			if u != nil {
				got = usageBrief(t, u)
			}
			if got != c.usage {
				t.Errorf("usage %s\nwant  %s", got, c.usage)
			}
		})
	}
}

func TestParseAgyUsage(t *testing.T) {
	now := othersNow(t)
	for _, c := range []struct{ name, in, want string }{
		{"nothing used: no reset times, 1970 or rolling", "" +
			"Gemini Models\tWeekly Limit Remaining\t100%\t2026-12-06T13:28:04Z\n" +
			"Gemini Models\tFive Hour Limit Remaining\t100%\t2026-11-30T12:04:05Z\n" +
			"Claude and GPT models\tWeekly Limit Remaining\t100%\t1970-01-01T00:00:00Z\n" +
			"Claude and GPT models\tFive Hour Limit Remaining\t100%\t1970-01-01T00:00:00Z\n",
			"Antigravity・Gemini: 5 小時 0% -, 每週 0% - / Antigravity・Claude/GPT: 5 小時 0% -, 每週 0% -"},
		{"used is 100 minus left", "" +
			"Gemini Models\tWeekly Limit Remaining\t88%\t2026-12-06T13:28:04Z\n" +
			"Gemini Models\tFive Hour Limit Remaining\t64%\t2026-11-30T08:30:42Z\n",
			"Antigravity・Gemini: 5 小時 36% 2026-11-30T16:30+08:00, 每週 12% 2026-12-06T21:28+08:00"},
		{"used with a reset in 1970",
			"Claude and GPT models\tWeekly Limit Remaining\t90%\t1970-01-01T00:00:00Z\n",
			"Antigravity・Claude/GPT: 每週 10% -"},
		{"other group and window names", "" +
			"Flash models\tDaily Limit Remaining\t50%\t2026-12-01T00:00:00Z\n" +
			"Flash models\tWeekly Limit Remaining\t80%\t2026-12-06T13:28:04Z\n" +
			"Flash models\tFive Hour Limit Remaining\t90%\t2026-11-30T08:30:42Z\n" +
			"Imagen\tMonthly Quota\t75%\t2026-12-31T16:00:00Z\n",
			"Antigravity・Flash: 5 小時 10% 2026-11-30T16:30+08:00, 每週 20% 2026-12-06T21:28+08:00, Daily 50% 2026-12-01T08:00+08:00" +
				" / Antigravity・Imagen: Monthly Quota 25% 2027-01-01T00:00+08:00"},
		{"lines it cannot read are skipped", "" +
			"Checking usage…\r\n" +
			"Group\tWindow\tLeft\tResets\r\n" +
			"Gemini Models\tWeekly Limit Remaining\t87.5%\t2026-12-06T13:28:04Z\r\n" +
			"Gemini Models\tFive Hour Limit Remaining\t64\t2026-11-30T08:30:42Z\r\n" +
			"Gemini Models\tFive Hour Limit Remaining\t%\t2026-11-30T08:30:42Z\r\n" +
			"Gemini Models\tFive Hour Limit Remaining\t64%\r\n" +
			"\tFive Hour Limit Remaining\t64%\t2026-11-30T08:30:42Z\r\n" +
			"Claude and GPT models\tFive Hour Limit Remaining\t70%\tsoon\r\n",
			"Antigravity・Gemini: 每週 13% 2026-12-06T21:28+08:00 / Antigravity・Claude/GPT: 5 小時 30% -"},
		{"error message", "Error: not signed in. Run agy to sign in.\n", ""},
		{"empty", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := brief(t, parseAgyUsage(c.in, now), now); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

// TestCodexUsageEndsByUTC: the server counts UTC days, so "two days before today" is counted in UTC too. At 07:30 on
// 11-30 in Taipei it is still 11-29 in UTC, so the series ends at 11-27.
func TestCodexUsageEndsByUTC(t *testing.T) {
	now := time.Date(2026, 11, 30, 7, 30, 0, 0, othersNow(t).Location())
	u, err := parseCodexUsage([]byte(`{"id":3,"result":{"dailyUsageBuckets":[{"startDate":"2026-11-20","tokens":5}]}}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Daily[len(u.Daily)-1][0]; got != "2026-11-27" {
		t.Errorf("daily ends at %v, want 2026-11-27", got)
	}
}

func TestFindCLIAndCLICommandFnmPATH(t *testing.T) {
	home := t.TempDir()
	fnmBin := filepath.Join(home, ".local/share/fnm/aliases/default/bin")
	if err := os.MkdirAll(fnmBin, 0o755); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(fnmBin, "fake-node")
	if err := os.WriteFile(sibling, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(fnmBin, "codex")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\nexec fake-node\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", "/usr/bin:/bin")
	if got := findCLI(home, "codex"); got != cli {
		t.Fatalf("findCLI = %q, want %q", got, cli)
	}
	cmd, err := cliCommand(context.Background(), home, cli)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(cmd.Dir)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("cliCommand failed under bare PATH: %v", err)
	}
	if strings.TrimSpace(string(out)) != "ok" {
		t.Fatalf("cliCommand output = %q, want ok", out)
	}
}

func TestOtherLimitClampingAndNegativeCodexTokens(t *testing.T) {
	now := othersNow(t)
	resets := now.Add(2 * time.Hour)
	neg := otherLimit("5 小時", -5, resets, now)
	if neg.Percent != 0 || neg.Resets != nil {
		t.Fatalf("negative used should clamp to 0 and clear reset: %+v", neg)
	}
	over := otherLimit("5 小時", 130, resets, now)
	if over.Percent != 100 || over.Resets == nil {
		t.Fatalf("over-100 used should clamp to 100: %+v", over)
	}
	u, err := parseCodexUsage([]byte(`{"id":3,"result":{"dailyUsageBuckets":[{"startDate":"2026-11-29","tokens":-500},{"startDate":"2026-11-29","tokens":25}]}}`), now)
	if err != nil {
		t.Fatal(err)
	}
	last := u.Daily[len(u.Daily)-1]
	if last[1] != int64(25) {
		t.Fatalf("negative bucket token not clamped: %+v", last)
	}
}
