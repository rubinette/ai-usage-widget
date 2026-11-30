package main

import (
	"fmt"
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
