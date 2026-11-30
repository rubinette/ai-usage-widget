package main

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// round rounds half to even on the exact binary value, as Python's round does.
func round(x float64, digits int) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', digits, 64), 64)
	return v
}

// median is the upper median: the middle element after sorting.
func median[T cmp.Ordered](xs []T) T {
	s := slices.Sorted(slices.Values(xs))
	return s[len(s)/2]
}

type totals struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheWrite int64 `json:"cache_write"`
	CacheRead  int64 `json:"cache_read"`
	Replies    int64 `json:"replies"`
	Actual     int64 `json:"actual"`
	Cache      int64 `json:"cache"`
	Total      int64 `json:"total"`
}

type dayUse struct {
	Date   string `json:"date"`
	Actual int64  `json:"actual"`
	Cache  int64  `json:"cache"`
}

type costs struct {
	Daily  [][2]any  `json:"daily"`
	Models [][2]any  `json:"models"`
	Months [][3]any  `json:"months"`
	Prices priceMeta `json:"prices"`
}

// summary is ai-usage.json, the widget's only input. Tuples are JSON arrays.
type summary struct {
	Generated       string            `json:"generated"`
	Range           [2]string         `json:"range"`
	Last30          totals            `json:"last30"`
	Prev30          totals            `json:"prev30"`
	Today           totals            `json:"today"`
	Daily           []dayUse          `json:"daily"`
	Models          [][2]any          `json:"models"`
	Costs           costs             `json:"costs"`
	Calendar        [][2]any          `json:"calendar"`
	BestStreak      int               `json:"best_streak"`
	Streak          int               `json:"streak"`
	ActiveDays      int               `json:"active_days"`
	Lifetime        int64             `json:"lifetime"` // every ledger day's tokens, cache included
	Peak            int64             `json:"peak"`     // the largest one-day sum of those tokens
	Busiest         dayUse            `json:"busiest"`
	Hours           [24][2]int64      `json:"hours"`
	Weekdays        [7]int64          `json:"weekdays"`
	Projects        [][3]any          `json:"projects"`
	LongestReply    [2]any            `json:"longest_reply"`
	CostUSD         float64           `json:"cost_usd"`
	CostNoCacheUSD  float64           `json:"cost_nocache_usd"`
	UnpricedModels  []string          `json:"unpriced_models"`
	Tools           [][2]any          `json:"tools"`
	ToolCalls       int64             `json:"tool_calls"`
	Sessions        int               `json:"sessions"`
	LongestSession  [3]any            `json:"longest_session"`
	SubagentReplies int64             `json:"subagent_replies"`
	ThinkingBlocks  int64             `json:"thinking_blocks"`
	TodaySpan       [2]*string        `json:"today_span"`
	Insights        map[string]any    `json:"insights"`
	Limits          []limit           `json:"limits"`
	Others          []otherPlan       `json:"others"`
	Codex           *codexUsage       `json:"codex"`
	Antigravity     *antigravityUsage `json:"antigravity"`
}

// calendarDays is how many days the half-year heat maps show, ending with the newest day.
const calendarDays = 182

func dayAgo(now time.Time, n int) string {
	y, m, dd := now.Date()
	return time.Date(y, m, dd-n, 12, 0, 0, 0, time.UTC).Format(dateLayout)
}

func rangeTotals(rows *ordered[rowKey, counts], lo, hi string) totals {
	var t counts
	for k, r := range rows.m {
		if lo <= k.day && k.day <= hi {
			for i := range t {
				t[i] += r[i]
			}
		}
	}
	return totals{t[0], t[1], t[2], t[3], t[4], t[0] + t[1], t[2] + t[3], t.tokens()}
}

func topCounts(o *ordered[string, int64], n int) [][2]any {
	out := [][2]any{}
	for _, k := range o.top(n, func(v *int64) float64 { return float64(*v) }) {
		out = append(out, [2]any{k, *o.m[k]})
	}
	return out
}

func calendarSeries(now time.Time, perDay map[string]int64) [][2]any {
	out := make([][2]any, 0, calendarDays)
	for n := calendarDays - 1; n >= 0; n-- {
		day := dayAgo(now, n)
		out = append(out, [2]any{day, perDay[day]})
	}
	return out
}

func bestStreak(perDay map[string]int64) int {
	best, run, prev := 0, 0, time.Time{}
	for _, day := range slices.Sorted(maps.Keys(perDay)) {
		if perDay[day] == 0 {
			continue
		}
		cur, _ := time.Parse(dateLayout, day)
		if !prev.IsZero() && cur.Sub(prev) == 24*time.Hour {
			run++
		} else {
			run = 1
		}
		best, prev = max(best, run), cur
	}
	return best
}

func summarize(e env, s *scan, meta priceMeta) summary {
	d := func(n int) string { return dayAgo(e.now, n) }
	total := func(lo, hi string) totals { return rangeTotals(&s.rows, lo, hi) }
	sum := summary{Generated: e.now.Format(secondsLayout), Range: [2]string{d(29), d(0)},
		Last30: total(d(29), d(0)), Prev30: total(d(59), d(30)), Today: total(d(0), d(0)),
		Hours: s.hours, Weekdays: s.weekdays, LongestReply: [2]any{s.longestTokens, s.longestDay},
		CostUSD: round(s.cost, 2), CostNoCacheUSD: round(s.costNoCache, 2), SubagentReplies: s.subReplies,
		ThinkingBlocks: s.thinking, Sessions: len(s.sessions)}
	for n := 29; n >= 0; n-- {
		x := total(d(n), d(n))
		sum.Daily = append(sum.Daily, dayUse{d(n), x.Actual, x.Cache})
		if x.Actual > 0 || x.Cache > 0 {
			sum.ActiveDays++
		}
		if n == 29 || x.Actual > sum.Busiest.Actual {
			sum.Busiest = sum.Daily[len(sum.Daily)-1]
		}
	}

	var byModel ordered[string, int64]
	perDay, active, dayTokens := map[string]int64{}, map[string]bool{}, map[string]int64{}
	for _, k := range s.rows.keys {
		r := s.rows.m[k]
		if k.day >= d(29) {
			*byModel.at(k.model) += r.tokens()
		}
		perDay[k.day] += r[0] + r[1]
		dayTokens[k.day] += r.tokens()
		sum.Lifetime += r.tokens()
		active[k.day] = true
	}
	for _, n := range dayTokens {
		sum.Peak = max(sum.Peak, n)
	}
	sum.Models = topCounts(&byModel, 5)
	for active[d(sum.Streak)] {
		sum.Streak++
	}
	// Half a year of daily actual use for the calendar heat map (the ledger keeps days whose transcripts are gone),
	// and the longest run of active days ever recorded.
	sum.Calendar = calendarSeries(e.now, perDay)
	sum.BestStreak = bestStreak(perDay)

	// Monthly API-price estimate from the ledger (it outlives the transcripts). The ledger does not split cache writes
	// by TTL, so they are priced with the last 30 days' share of 1-hour writes.
	w1h, w5m := s.ins["write_1h"], s.ins["write_5m"]
	share1h := 0.0
	if w1h+w5m > 0 {
		share1h = float64(w1h) / float64(w1h+w5m)
	}
	type month struct {
		usd  float64
		days map[string]bool
	}
	months := map[string]*month{}
	for _, k := range s.rows.keys {
		pr, ok := s.prices.base[k.model]
		if !ok {
			continue
		}
		r, ym := s.rows.m[k], k.day[:min(7, len(k.day))]
		m := months[ym]
		if m == nil {
			m = &month{days: map[string]bool{}}
			months[ym] = m
		}
		m.usd += (float64(r[0])*pr[0] + float64(r[1])*pr[4] + float64(r[2])*(pr[1]*(1-share1h)+pr[2]*share1h) + float64(r[3])*pr[3]) / 1e6
		m.days[k.day] = true
	}
	sum.Costs = costs{Daily: [][2]any{}, Models: [][2]any{}, Months: [][3]any{}, Prices: meta}
	for _, x := range sum.Daily {
		sum.Costs.Daily = append(sum.Costs.Daily, [2]any{x.Date, round(s.costDay[x.Date], 2)})
	}
	for _, m := range s.costModel.top(5, func(v *float64) float64 { return *v }) {
		sum.Costs.Models = append(sum.Costs.Models, [2]any{m, round(*s.costModel.m[m], 2)})
	}
	keys := slices.Sorted(maps.Keys(months))
	for _, k := range keys[max(0, len(keys)-6):] {
		sum.Costs.Months = append(sum.Costs.Months, [3]any{k, round(months[k].usd, 2), len(months[k].days)})
	}

	sum.Projects = [][3]any{}
	for _, p := range s.projects.top(5, func(v *[2]int64) float64 { return float64(v[0]) }) {
		sum.Projects = append(sum.Projects, [3]any{p, s.projects.m[p][0], s.projects.m[p][1]})
	}
	sum.UnpricedModels = slices.Sorted(maps.Keys(s.unpriced))
	if sum.UnpricedModels == nil {
		sum.UnpricedModels = []string{}
	}
	sum.Tools = topCounts(&s.tools, 8)
	for _, n := range s.tools.m {
		sum.ToolCalls += *n
	}
	longest := session{}
	for _, ss := range s.sessions {
		if c := cmp.Or(cmp.Compare(ss.replies, longest.replies), cmp.Compare(ss.project, longest.project), cmp.Compare(ss.day, longest.day)); c > 0 {
			longest = *ss
		}
	}
	sum.LongestSession = [3]any{longest.replies, longest.project, longest.day}
	for i, hm := range s.todaySpan {
		if hm != "" {
			sum.TodaySpan[i] = &hm
		}
	}
	sum.Insights = insights(s, w1h, w5m)
	return sum
}

func insights(s *scan, w1h, w5m int64) map[string]any {
	ins := map[string]any{"write_1h": w1h, "write_5m": w5m, "think_ms_median": 0, "think_ms_p90": 0,
		"compact_tokens_median": 0, "branches": len(s.branches)}
	for k, v := range s.ins {
		ins[k] = v
	}
	if len(s.thinkMs) > 0 {
		sorted := slices.Sorted(slices.Values(s.thinkMs))
		ins["think_ms_median"], ins["think_ms_p90"] = sorted[len(sorted)/2], sorted[int(float64(len(sorted))*0.9)]
	}
	if len(s.compactTokens) > 0 {
		ins["compact_tokens_median"] = median(s.compactTokens)
	}
	ins["sub_models"] = topCounts(&s.subModels, 5)
	versions := []any{}
	if len(s.versions.keys) > 0 {
		lo, hi := s.versions.keys[0], s.versions.keys[0]
		for _, v := range s.versions.keys {
			if slices.Compare(versionKey(v), versionKey(lo)) < 0 {
				lo = v
			}
			if slices.Compare(versionKey(v), versionKey(hi)) > 0 {
				hi = v
			}
		}
		versions = []any{lo, hi, len(s.versions.keys)}
	}
	ins["versions"] = versions
	// [model, replies, end-to-end, generation, time to first token (s), thinking, tool input]: medians
	speed := [][]any{}
	for _, m := range s.speed.top(len(s.speed.keys), func(v *speedSamples) float64 { return float64(len(v.e2e)) }) {
		sp := s.speed.m[m]
		if len(sp.e2e) < 30 {
			continue
		}
		row := []any{m, len(sp.e2e)}
		for _, xs := range [][]float64{sp.e2e, sp.gen, sp.ttft, sp.think, sp.tool} {
			if len(xs) == 0 {
				row = append(row, nil)
			} else {
				row = append(row, round(median(xs), 1))
			}
		}
		speed = append(speed, row)
	}
	ins["speed"] = speed
	return ins
}

// versionKey orders Claude Code versions by their numeric parts: "2.1.37" → [2 1 37].
func versionKey(v string) []int {
	var key []int
	for _, part := range strings.Split(v, ".") {
		if n, err := strconv.Atoi(part); err == nil && part != "" && strings.Trim(part, "0123456789") == "" {
			key = append(key, n)
		}
	}
	return key
}
