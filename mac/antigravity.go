package main

// Antigravity local token usage from ~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/transcript.jsonl.
//
// antigravity-daily.csv shares the ledger format with usage-daily.csv (one row per local day, model, and app)
// so counts survive conversation cleanup. There is no server-side Antigravity usage API, and legacy transcripts
// without token fields contribute nothing.

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const agyBrainRel = ".gemini/antigravity-cli/brain"

// antigravityUsage is Antigravity CLI's local token usage, grouped by local day.
// Daily has calendarDays [date, totalTokens] pairs ending today, or [] when Antigravity is present with no token rows.
type antigravityUsage struct {
	Daily          [][2]any `json:"daily"`
	Last30         totals   `json:"last30"`
	Prev30         totals   `json:"prev30"`
	Today          totals   `json:"today"`
	Lifetime       int64    `json:"lifetime"`
	Peak           int64    `json:"peak"`
	Streak         int      `json:"streak"`
	BestStreak     int      `json:"best_streak"`
	ActiveDays     int      `json:"active_days"`
	Since          string   `json:"since,omitempty"`
	Models         [][2]any `json:"models"`
	CostUSD        float64  `json:"cost_usd"`
	CostNoCacheUSD float64  `json:"cost_nocache_usd"`
	Costs          costs    `json:"costs"`
}

type agyEntry struct {
	StepIndex       int    `json:"step_index"`
	Type            string `json:"type"`
	Status          string `json:"status"`
	CreatedAt       string `json:"created_at"`
	Model           string `json:"model"`
	InputTokens     int64  `json:"input_tokens"`
	OutputTokens    int64  `json:"output_tokens"`
	CacheReadTokens int64  `json:"cache_read_tokens"`
}

type agyReplyKey struct {
	step             int
	createdAt, model string
	in, out, cache   int64
}

type agyRowCost struct {
	tokens            int64
	norm              string
	cost, costNoCache float64
}

// exportAntigravity scans local Antigravity CLI transcripts and merges them with antigravity-daily.csv.
// It returns nil when neither the agy CLI, the CLI brain directory, nor the ledger exists.
func exportAntigravity(e env, claudePrices prices) (*antigravityUsage, error) {
	return exportAntigravityWithCache(e, claudePrices, nil)
}

func exportAntigravityWithCache(e env, claudePrices prices, sc *scanCache) (*antigravityUsage, error) {
	ledger := filepath.Join(e.state, "antigravity-daily.csv")
	root := filepath.Join(e.home, agyBrainRel)
	present := findCLI(e.home, "agy") != ""
	if !present {
		if info, err := os.Stat(ledger); err == nil && !info.IsDir() {
			present = true
		}
	}
	if !present {
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			present = true
		}
	}
	if !present {
		return nil, nil
	}

	gp := loadGeminiPrices(e)
	y, m, dd := e.now.Date()
	since := time.Date(y, m, dd-e.days, 0, 0, 0, 0, time.Local)

	var rows ordered[rowKey, counts]
	seen := map[agyReplyKey]bool{}
	rowCosts := map[rowKey]*agyRowCost{}

	for _, cid := range entries(root) {
		if !isDir(root, cid) {
			continue
		}
		p := filepath.Join(root, cid.Name(), ".system_generated", "logs", "transcript.jsonl")
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(since) {
			continue
		}
		if err := scanAgyTranscriptWithCache(p, info, since, seen, &rows, gp, claudePrices, rowCosts, sc); err != nil {
			return nil, err
		}
	}

	if err := mergeLedger(ledger, &rows); err != nil {
		return nil, err
	}
	if len(rows.keys) > 0 {
		if err := writeLedger(ledger, &rows); err != nil {
			return nil, err
		}
	}
	return summarizeAntigravity(e.now, &rows, rowCosts, gp, claudePrices), nil
}

func parseAgyLine(ln []byte) (cachedAgyReply, bool) {
	if !bytes.Contains(ln, []byte(`"PLANNER_RESPONSE"`)) {
		return cachedAgyReply{}, false
	}
	var rec agyEntry
	if !decode(ln, &rec) || rec.Type != "PLANNER_RESPONSE" || rec.Status == "RUNNING" || rec.Status == "PENDING" {
		return cachedAgyReply{}, false
	}
	in := max(int64(0), rec.InputTokens)
	out := max(int64(0), rec.OutputTokens)
	cr := max(int64(0), rec.CacheReadTokens)
	if in+out+cr <= 0 {
		return cachedAgyReply{}, false
	}
	t, ok := parseTime(rec.CreatedAt)
	if !ok {
		return cachedAgyReply{}, false
	}
	return cachedAgyReply{
		Step:      rec.StepIndex,
		CreatedAt: rec.CreatedAt,
		TS:        t.UnixMicro(),
		Model:     cmp.Or(rec.Model, "unknown"),
		Input:     in,
		Output:    out,
		CacheRead: cr,
	}, true
}

func applyAgyReply(ar cachedAgyReply, since time.Time, seen map[agyReplyKey]bool, rows *ordered[rowKey, counts], gp, cp prices, rowCosts map[rowKey]*agyRowCost) {
	t := time.UnixMicro(ar.TS).In(time.Local)
	if t.Before(since) {
		return
	}
	key := agyReplyKey{ar.Step, ar.CreatedAt, ar.Model, ar.Input, ar.Output, ar.CacheRead}
	if seen[key] {
		return
	}
	seen[key] = true
	k := rowKey{t.Format(dateLayout), ar.Model, "CLI"}
	row := rows.at(k)
	row[0] += ar.Input
	row[1] += ar.Output
	row[3] += ar.CacheRead
	row[4]++
	if norm, pr, ok := lookupAgyPrice(ar.Model, ar.Input+ar.CacheRead, gp, cp); ok {
		c := (float64(ar.Input)*pr[0] + float64(ar.Output)*pr[4] + float64(ar.CacheRead)*pr[3]) / 1e6
		cn := (float64(ar.Input+ar.CacheRead)*pr[0] + float64(ar.Output)*pr[4]) / 1e6
		sc := rowCosts[k]
		if sc == nil {
			sc = &agyRowCost{norm: norm}
			rowCosts[k] = sc
		}
		sc.tokens += ar.Input + ar.Output + ar.CacheRead
		sc.cost += c
		sc.costNoCache += cn
	}
}

func scanAgyTranscriptWithCache(path string, info os.FileInfo, since time.Time, seen map[agyReplyKey]bool, rows *ordered[rowKey, counts], gp, cp prices, rowCosts map[rowKey]*agyRowCost, sc *scanCache) error {
	size, mtime := info.Size(), info.ModTime().UnixNano()
	if replies, ok := sc.getAgy(path, size, mtime); ok {
		for _, ar := range replies {
			applyAgyReply(ar, since, seen, rows, gp, cp, rowCosts)
		}
		return nil
	}

	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()

	r := bufio.NewReaderSize(f, 1<<20)
	var fileReplies []cachedAgyReply
	fileSeen := map[agyReplyKey]bool{}
	for {
		ln, err := r.ReadBytes('\n')
		if len(ln) > 0 {
			if ar, ok := parseAgyLine(ln); ok {
				key := agyReplyKey{ar.Step, ar.CreatedAt, ar.Model, ar.Input, ar.Output, ar.CacheRead}
				if !fileSeen[key] {
					fileSeen[key] = true
					fileReplies = append(fileReplies, ar)
				}
			}
		}
		if err == io.EOF {
			sc.putAgy(path, size, mtime, fileReplies)
			for _, ar := range fileReplies {
				applyAgyReply(ar, since, seen, rows, gp, cp, rowCosts)
			}
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func summarizeAntigravity(now time.Time, rows *ordered[rowKey, counts], rowCosts map[rowKey]*agyRowCost, gp, claudePrices prices) *antigravityUsage {
	d := func(n int) string { return dayAgo(now, n) }

	perDay := map[string]int64{}
	var byModel ordered[string, int64]
	var lifetime, peak int64
	hasUsage := false
	min30, max0 := d(29), d(0)

	type month struct {
		usd  float64
		days map[string]bool
	}
	months := map[string]*month{}
	costDay := map[string]float64{}
	var costModel ordered[string, float64]
	var cost30, costNoCache30 float64

	for _, k := range rows.keys {
		r := rows.m[k]
		tok := r.tokens()
		if tok > 0 {
			hasUsage = true
		}
		lifetime += tok
		perDay[k.day] += tok
		if k.day >= min30 && k.day <= max0 {
			*byModel.at(k.model) += tok
		}
		var norm string
		var c, cn float64
		var priced bool
		if sc := rowCosts[k]; sc != nil && sc.tokens == tok {
			norm, c, cn, priced = sc.norm, sc.cost, sc.costNoCache, true
		} else if n, pr, ok := lookupAgyPrice(k.model, 0, gp, claudePrices); ok {
			norm = n
			c = (float64(r[0])*pr[0] + float64(r[1])*pr[4] + float64(r[2])*pr[1] + float64(r[3])*pr[3]) / 1e6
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
				*costModel.at(norm) += c
			}
		}
	}
	for _, tok := range perDay {
		if tok > peak {
			peak = tok
		}
	}

	activeDays, since := ledgerSpan(perDay)
	u := &antigravityUsage{
		Daily:          [][2]any{},
		Last30:         rangeTotals(rows, min30, max0),
		Prev30:         rangeTotals(rows, d(59), d(30)),
		Today:          rangeTotals(rows, max0, max0),
		Lifetime:       lifetime,
		Peak:           peak,
		ActiveDays:     activeDays,
		Since:          since,
		Models:         [][2]any{},
		CostUSD:        round(cost30, 2),
		CostNoCacheUSD: round(costNoCache30, 2),
		Costs:          costs{Daily: [][2]any{}, Models: [][2]any{}, Months: [][3]any{}, Prices: gp.meta},
	}
	for _, m := range byModel.top(5, func(v *int64) float64 { return float64(*v) }) {
		u.Models = append(u.Models, [2]any{m, *byModel.m[m]})
	}
	if !hasUsage {
		return u
	}

	u.Daily = calendarSeries(now, perDay)
	u.Streak = currentStreak(now, perDay)
	u.BestStreak = bestStreak(perDay)
	for n := 29; n >= 0; n-- {
		day := d(n)
		u.Costs.Daily = append(u.Costs.Daily, [2]any{day, round(costDay[day], 2)})
	}
	for _, m := range costModel.top(5, func(v *float64) float64 { return *v }) {
		u.Costs.Models = append(u.Costs.Models, [2]any{m, round(*costModel.m[m], 2)})
	}
	keys := slices.Sorted(maps.Keys(months))
	for _, k := range keys[max(0, len(keys)-6):] {
		u.Costs.Months = append(u.Costs.Months, [3]any{k, round(months[k].usd, 2), len(months[k].days)})
	}
	return u
}
