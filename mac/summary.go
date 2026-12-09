package main

import (
	"maps"
	"slices"
	"strconv"
	"time"
)

// round rounds half to even on the exact binary value, as Python's round does.
func round(x float64, digits int) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', digits, 64), 64)
	return v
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
	Generated      string            `json:"generated"`
	Range          [2]string         `json:"range"`
	Last30         totals            `json:"last30"`
	Prev30         totals            `json:"prev30"`
	Today          totals            `json:"today"`
	Daily          []dayUse          `json:"daily"`
	Costs          costs             `json:"costs"`
	Calendar       [][2]any          `json:"calendar"`
	BestStreak     int               `json:"best_streak"`
	Streak         int               `json:"streak"`
	ActiveDays     int               `json:"active_days"`     // distinct ledger days with tokens > 0
	Since          string            `json:"since,omitempty"` // earliest YYYY-MM-DD ledger day with tokens > 0
	Lifetime       int64             `json:"lifetime"` // every ledger day's tokens, cache included
	Peak           int64             `json:"peak"`     // the largest one-day sum of those tokens
	CostUSD        float64           `json:"cost_usd"`
	CostNoCacheUSD float64           `json:"cost_nocache_usd"`
	Limits         []limit           `json:"limits"`
	Others         []otherPlan       `json:"others"`
	Codex          *codexUsage       `json:"codex"`
	Antigravity    *antigravityUsage `json:"antigravity"`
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

// currentStreak counts consecutive active days ending today, or ending yesterday when today has no usage yet.
func currentStreak(now time.Time, perDay map[string]int64) int {
	offset := 0
	if perDay[dayAgo(now, 0)] <= 0 {
		if perDay[dayAgo(now, 1)] <= 0 {
			return 0
		}
		offset = 1
	}
	n := 0
	for perDay[dayAgo(now, offset+n)] > 0 {
		n++
	}
	return n
}

// ledgerSpan returns the count of active days (tokens > 0) and the earliest active YYYY-MM-DD date.
func ledgerSpan(perDay map[string]int64) (activeDays int, since string) {
	for day, tok := range perDay {
		if tok <= 0 {
			continue
		}
		activeDays++
		if since == "" || day < since {
			since = day
		}
	}
	return activeDays, since
}

func summarize(e env, s *scan, meta priceMeta) summary {
	d := func(n int) string { return dayAgo(e.now, n) }
	total := func(lo, hi string) totals { return rangeTotals(&s.rows, lo, hi) }
	sum := summary{Generated: e.now.Format(secondsLayout), Range: [2]string{d(29), d(0)},
		Last30: total(d(29), d(0)), Prev30: total(d(59), d(30)), Today: total(d(0), d(0))}
	for n := 29; n >= 0; n-- {
		x := total(d(n), d(n))
		sum.Daily = append(sum.Daily, dayUse{d(n), x.Actual, x.Cache})
	}

	perDay, dayTokens := map[string]int64{}, map[string]int64{}
	for _, k := range s.rows.keys {
		r := s.rows.m[k]
		perDay[k.day] += r[0] + r[1]
		dayTokens[k.day] += r.tokens()
		sum.Lifetime += r.tokens()
	}
	for _, n := range dayTokens {
		sum.Peak = max(sum.Peak, n)
	}
	sum.Streak = currentStreak(e.now, dayTokens)
	sum.ActiveDays, sum.Since = ledgerSpan(dayTokens)
	// Half a year of daily actual use for the calendar heat map (the ledger keeps days whose transcripts are gone),
	// and the longest run of active days ever recorded.
	sum.Calendar = calendarSeries(e.now, perDay)
	sum.BestStreak = bestStreak(perDay)

	// API-price estimate: prefer exact per-reply pricing from scanned transcripts (preserving Haiku long-prompt
	// tiers and 5m/1h write TTLs), and fall back to the ledger for days whose transcripts were cleaned up.
	share1h := 0.0
	if s.write1h+s.write5m > 0 {
		share1h = float64(s.write1h) / float64(s.write1h+s.write5m)
	}
	type month struct {
		usd  float64
		days map[string]bool
	}
	months := map[string]*month{}
	costDay := map[string]float64{}
	var costModel ordered[string, float64]
	var cost30, costNoCache30 float64
	min30, max0 := d(29), d(0)
	for _, k := range s.rows.keys {
		r := s.rows.m[k]
		var c, cn float64
		var priced bool
		if sc := s.rowCosts[k]; sc != nil && sc.tokens == r.tokens() {
			c, cn, priced = sc.cost, sc.costNoCache, true
		} else if pr, ok := lookupClaudePrice(k.model, 0, s.prices); ok {
			c = (float64(r[0])*pr[0] + float64(r[1])*pr[4] + float64(r[2])*(pr[1]*(1-share1h)+pr[2]*share1h) + float64(r[3])*pr[3]) / 1e6
			cn = (float64(r[0]+r[2]+r[3])*pr[0] + float64(r[1])*pr[4]) / 1e6
			priced = true
		}
		if priced {
			ym := k.day[:min(7, len(k.day))]
			m := months[ym]
			if m == nil {
				m = &month{days: map[string]bool{}}
				months[ym] = m
			}
			m.usd += c
			m.days[k.day] = true
			if k.day >= min30 && k.day <= max0 {
				cost30 += c
				costNoCache30 += cn
				costDay[k.day] += c
				*costModel.at(k.model) += c
			}
		}
	}
	sum.CostUSD = round(cost30, 2)
	sum.CostNoCacheUSD = round(costNoCache30, 2)
	sum.Costs = costs{Daily: [][2]any{}, Models: [][2]any{}, Months: [][3]any{}, Prices: meta}
	for _, x := range sum.Daily {
		sum.Costs.Daily = append(sum.Costs.Daily, [2]any{x.Date, round(costDay[x.Date], 2)})
	}
	for _, m := range costModel.top(5, func(v *float64) float64 { return *v }) {
		sum.Costs.Models = append(sum.Costs.Models, [2]any{m, round(*costModel.m[m], 2)})
	}
	keys := slices.Sorted(maps.Keys(months))
	for _, k := range keys[max(0, len(keys)-6):] {
		sum.Costs.Months = append(sum.Costs.Months, [3]any{k, round(months[k].usd, 2), len(months[k].days)})
	}
	return sum
}
