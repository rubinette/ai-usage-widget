package main

// Antigravity local token usage from ~/.gemini/{antigravity-cli,antigravity,antigravity-ide}/brain/<id>/.system_generated/logs/transcript.jsonl.
//
// antigravity-daily.csv shares the ledger format with usage-daily.csv (one row per local day, model, and app: CLI,
// App, or IDE) so counts survive conversation cleanup. There is no server-side Antigravity usage API, and legacy
// transcripts without token fields contribute nothing.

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

var agyDirs = []struct{ app, rel string }{
	{"CLI", ".gemini/antigravity-cli/brain"},
	{"App", ".gemini/antigravity/brain"},
	{"IDE", ".gemini/antigravity-ide/brain"},
}

// antigravityUsage is Antigravity's local token usage across CLI, App, and IDE transcripts, grouped by local day.
// Daily has calendarDays [date, totalTokens] pairs ending today, or [] when Antigravity is present with no token rows.
type antigravityUsage struct {
	Daily      [][2]any `json:"daily"`
	Last30     totals   `json:"last30"`
	Prev30     totals   `json:"prev30"`
	Today      totals   `json:"today"`
	Lifetime   int64    `json:"lifetime"`
	Peak       int64    `json:"peak"`
	Streak     int      `json:"streak"`
	BestStreak int      `json:"best_streak"`
	Models     [][2]any `json:"models"`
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

// exportAntigravity scans local Antigravity transcripts and merges them with antigravity-daily.csv.
// It returns nil when neither the agy CLI, any Antigravity brain directory, nor the ledger exists.
func exportAntigravity(e env) (*antigravityUsage, error) {
	ledger := filepath.Join(e.state, "antigravity-daily.csv")
	present := findCLI(e.home, "agy") != ""
	if !present {
		if info, err := os.Stat(ledger); err == nil && !info.IsDir() {
			present = true
		}
	}
	if !present {
		for _, d := range agyDirs {
			if info, err := os.Stat(filepath.Join(e.home, d.rel)); err == nil && info.IsDir() {
				present = true
				break
			}
		}
	}
	if !present {
		return nil, nil
	}

	y, m, dd := e.now.Date()
	since := time.Date(y, m, dd-e.days, 0, 0, 0, 0, time.Local)

	var rows ordered[rowKey, counts]
	seen := map[agyReplyKey]bool{}

	for _, d := range agyDirs {
		root := filepath.Join(e.home, d.rel)
		for _, cid := range entries(root) {
			if !isDir(root, cid) {
				continue
			}
			p := filepath.Join(root, cid.Name(), ".system_generated", "logs", "transcript.jsonl")
			info, err := os.Stat(p)
			if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(since) {
				continue
			}
			if err := scanAgyTranscript(p, d.app, since, seen, &rows); err != nil {
				return nil, err
			}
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
	return summarizeAntigravity(e.now, &rows), nil
}

func scanAgyTranscript(path, app string, since time.Time, seen map[agyReplyKey]bool, rows *ordered[rowKey, counts]) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()

	r := bufio.NewReaderSize(f, 1<<20)
	for {
		ln, err := r.ReadBytes('\n')
		if len(ln) > 0 && bytes.Contains(ln, []byte(`"PLANNER_RESPONSE"`)) {
			var rec agyEntry
			if decode(ln, &rec) && rec.Type == "PLANNER_RESPONSE" && rec.Status != "RUNNING" && rec.Status != "PENDING" {
				in := max(int64(0), rec.InputTokens)
				out := max(int64(0), rec.OutputTokens)
				cr := max(int64(0), rec.CacheReadTokens)
				if in+out+cr > 0 {
					if t, ok := parseTime(rec.CreatedAt); ok && !t.Before(since) {
						model := cmp.Or(rec.Model, "unknown")
						key := agyReplyKey{rec.StepIndex, rec.CreatedAt, model, in, out, cr}
						if !seen[key] {
							seen[key] = true
							row := rows.at(rowKey{t.Format(dateLayout), model, app})
							row[0] += in
							row[1] += out
							row[3] += cr
							row[4]++
						}
					}
				}
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func summarizeAntigravity(now time.Time, rows *ordered[rowKey, counts]) *antigravityUsage {
	d := func(n int) string {
		y, m, dd := now.Date()
		return time.Date(y, m, dd-n, 12, 0, 0, 0, time.UTC).Format(dateLayout)
	}
	rangeTotals := func(lo, hi string) totals {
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

	perDay := map[string]int64{}
	var byModel ordered[string, int64]
	var lifetime, peak int64
	hasUsage := false
	min30, max0 := d(29), d(0)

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
	}
	for _, tok := range perDay {
		if tok > peak {
			peak = tok
		}
	}

	u := &antigravityUsage{
		Daily:    [][2]any{},
		Last30:   rangeTotals(min30, max0),
		Prev30:   rangeTotals(d(59), d(30)),
		Today:    rangeTotals(max0, max0),
		Lifetime: lifetime,
		Peak:     peak,
		Models:   [][2]any{},
	}
	for _, m := range byModel.top(5, func(v *int64) float64 { return float64(*v) }) {
		u.Models = append(u.Models, [2]any{m, *byModel.m[m]})
	}
	if !hasUsage {
		return u
	}

	for n := calendarDays - 1; n >= 0; n-- {
		day := d(n)
		u.Daily = append(u.Daily, [2]any{day, perDay[day]})
	}
	for perDay[d(u.Streak)] > 0 {
		u.Streak++
	}
	run, prev := 0, time.Time{}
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
		u.BestStreak, prev = max(u.BestStreak, run), cur
	}
	return u
}
