package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

type statusPool struct {
	Name      string
	ShortName string
	Models    *string
	Plan      *string
	Limits    []limit
}

type statusJSONPool struct {
	Name          string            `json:"name"`
	Models        *string           `json:"models,omitempty"`
	Plan          *string           `json:"plan,omitempty"`
	CachedMinutes int               `json:"cached_minutes,omitempty"`
	Limits        []statusJSONLimit `json:"limits"`
}

type statusJSONLimit struct {
	Label            string  `json:"label"`
	EffectivePercent int     `json:"effective_percent"`
	PacePercent      *int    `json:"pace_percent,omitempty"`
	Resets           *string `json:"resets,omitempty"`
	ResetInMinutes   *int    `json:"reset_in_minutes,omitempty"`
	ResetText        string  `json:"reset_text"`
}

type statusJSONUsage struct {
	Provider       string   `json:"provider"`
	Last30Tokens   int64    `json:"last30_tokens"`
	Last30Actual   *int64   `json:"last30_actual,omitempty"`
	LatestDate     string   `json:"latest_date,omitempty"`
	LatestTokens   int64    `json:"latest_tokens"`
	LifetimeTokens *int64   `json:"lifetime_tokens,omitempty"`
	StreakDays     *int64   `json:"streak_days,omitempty"`
	CostUSD        *float64 `json:"cost_usd,omitempty"`
	CacheSavedUSD  *float64 `json:"cache_saved_usd,omitempty"`
}

type statusJSONReport struct {
	Generated          string            `json:"generated"`
	AgeMinutes         int               `json:"age_minutes"`
	Stale              bool              `json:"stale"`
	Pools              []statusJSONPool  `json:"pools"`
	Usage              []statusJSONUsage `json:"usage"`
	TotalCostUSD       *float64          `json:"total_cost_usd,omitempty"`
	TotalCacheSavedUSD *float64          `json:"total_cache_saved_usd,omitempty"`
}

func normalizeProvider(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "claude":
		return "claude", true
	case "codex", "chatgpt":
		return "codex", true
	case "antigravity", "agy":
		return "antigravity", true
	default:
		return "", false
	}
}

func matchPool(p statusPool, provider string) bool {
	switch provider {
	case "":
		return true
	case "claude":
		return p.Name == "Claude"
	case "codex":
		return p.Name == "ChatGPT"
	case "antigravity":
		return p.Name == "Antigravity"
	default:
		return false
	}
}

func runStatus(args []string, now time.Time) int {
	return runStatusTo(args, now, os.Stdout, os.Stderr)
}

func runStatusTo(args []string, now time.Time, stdout, stderr io.Writer) int {
	var compact, asJSON bool
	var watchSec int
	var provider string
	var positional []string
	endFlags := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !endFlags && a == "--" {
			endFlags = true
			continue
		}
		if !endFlags && strings.HasPrefix(a, "-") && a != "-" {
			if val, ok := strings.CutPrefix(a, "--provider="); ok {
				norm, valid := normalizeProvider(val)
				if !valid {
					fmt.Fprintf(stderr, "status: unknown provider %q (want claude, codex, or antigravity)\n%s", val, usageText)
					return 2
				}
				provider = norm
				continue
			}
			if val, ok := strings.CutPrefix(a, "--watch="); ok {
				n, err := strconv.Atoi(val)
				if err != nil || n <= 0 {
					fmt.Fprintf(stderr, "status: invalid watch interval %q (want positive seconds)\n%s", val, usageText)
					return 2
				}
				watchSec = n
				continue
			}
			switch a {
			case "-c", "--compact":
				compact = true
			case "--json":
				asJSON = true
			case "-w", "--watch":
				watchSec = 5
				if i+1 < len(args) {
					if n, err := strconv.Atoi(args[i+1]); err == nil {
						if n <= 0 {
							fmt.Fprintf(stderr, "status: invalid watch interval %q (want positive seconds)\n%s", args[i+1], usageText)
							return 2
						}
						watchSec = n
						i++
					}
				}
			case "-p", "--provider":
				if i+1 >= len(args) {
					fmt.Fprintf(stderr, "status: missing value for %s\n%s", a, usageText)
					return 2
				}
				i++
				norm, valid := normalizeProvider(args[i])
				if !valid {
					fmt.Fprintf(stderr, "status: unknown provider %q (want claude, codex, or antigravity)\n%s", args[i], usageText)
					return 2
				}
				provider = norm
			case "-h", "--help":
				fmt.Fprint(stdout, usageText)
				return 0
			default:
				fmt.Fprintf(stderr, "status: unknown flag %s\n%s", a, usageText)
				return 2
			}
			continue
		}
		positional = append(positional, a)
	}
	if compact && asJSON {
		fmt.Fprintln(stderr, "status: cannot combine --compact and --json")
		return 2
	}
	if watchSec > 0 && asJSON {
		fmt.Fprintln(stderr, "status: cannot combine --watch and --json")
		return 2
	}
	if len(positional) > 1 {
		fmt.Fprint(stderr, usageText)
		return 2
	}

	var path string
	if len(positional) == 1 {
		path = positional[0]
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		path = filepath.Join(resolveWidgetDir(home), "ai-usage.json")
	}

	isTTY := false
	if f, ok := stdout.(*os.File); ok {
		if fi, err := f.Stat(); err == nil && (fi.Mode()&os.ModeCharDevice) != 0 {
			isTTY = true
		}
	}
	useColor := isTTY && os.Getenv("NO_COLOR") == ""

	if watchSec > 0 {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		ticker := time.NewTicker(time.Duration(watchSec) * time.Second)
		defer ticker.Stop()
		footer := ""
		if !compact {
			footer = fmt.Sprintf("每 %d 秒自動更新・按 Ctrl-C 結束", watchSec)
			if useColor {
				footer = "\x1b[2m" + footer + "\x1b[0m"
			}
		}
		return watchLoop(ctx, now, ticker.C, func(t time.Time) (string, error) {
			d, err := readStatusDoc(path)
			if err != nil {
				return "", err
			}
			return formatStatus(d, t, provider, compact, useColor), nil
		}, stdout, stderr, isTTY, footer)
	}

	d, err := readStatusDoc(path)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", " ")
		if err := enc.Encode(buildStatusJSON(d, now, provider)); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}

	fmt.Fprint(stdout, formatStatus(d, now, provider, compact, useColor))
	return 0
}

func readStatusDoc(path string) (summary, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return summary{}, fmt.Errorf("讀不到 %s：%w", path, err)
	}
	var d summary
	if err := json.Unmarshal(b, &d); err != nil {
		return summary{}, fmt.Errorf("無法解析 %s：%w", path, err)
	}
	if _, err := time.Parse(time.RFC3339, d.Generated); err != nil {
		return summary{}, fmt.Errorf("無法解析 %s 的產生時間：%w", path, err)
	}
	return d, nil
}

func watchLoop(ctx context.Context, initial time.Time, tick <-chan time.Time, render func(time.Time) (string, error), out, errOut io.Writer, clear bool, footer string) int {
	writeFrame := func(txt string) {
		if clear {
			fmt.Fprint(out, "\x1b[H\x1b[2J")
		}
		fmt.Fprint(out, txt)
		if footer != "" {
			fmt.Fprintln(out, footer)
		}
	}
	txt, err := render(initial)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	writeFrame(txt)
	for {
		select {
		case <-ctx.Done():
			return 0
		case t := <-tick:
			txt, err := render(t)
			if err != nil {
				fmt.Fprintln(errOut, err)
				continue
			}
			writeFrame(txt)
		}
	}
}

func parseTimestamp(s string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if t, err := time.Parse(minuteLayout, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func effectiveLimitPct(x limit, now time.Time) int {
	if x.Resets != nil {
		if t, ok := parseTimestamp(*x.Resets); ok && !t.After(now) {
			return 0
		}
	}
	return x.Percent
}

func windowHours(label string) float64 {
	switch label {
	case "5 小時":
		return 5
	case "每週":
		return 168
	}
	if strings.HasPrefix(label, "每週 ") {
		return 168
	}
	if s, ok := strings.CutSuffix(label, " 小時"); ok {
		if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			return v
		}
	}
	if s, ok := strings.CutSuffix(label, " 天"); ok {
		if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			return v * 24
		}
	}
	return 0
}

func pacePercent(x limit, now time.Time) (int, bool) {
	h := windowHours(x.Label)
	if h <= 0 || x.Resets == nil {
		return 0, false
	}
	t, ok := parseTimestamp(*x.Resets)
	if !ok || !t.After(now) {
		return 0, false
	}
	ref := now
	if x.At != "" {
		if at, ok := parseTimestamp(x.At); ok && !at.After(now) {
			ref = at
		}
	}
	left := t.Sub(ref).Hours()
	used := h - left
	minUsed := max(0.25, h*0.02)
	if left <= 0 || used < minUsed {
		return 0, false
	}
	pct := effectiveLimitPct(x, now)
	return min(999, int(math.Round(float64(pct)/used*h))), true
}

func formatReset(x limit, now time.Time) string {
	if x.Resets == nil {
		if x.Percent == 0 {
			return "未使用"
		}
		if x.At != "" {
			if t, ok := parseTimestamp(x.At); ok {
				return t.In(time.Local).Format("1/2 15:04")
			}
			return x.At
		}
		return "–"
	}
	t, ok := parseTimestamp(*x.Resets)
	if !ok {
		return "–"
	}
	t = t.In(time.Local)
	d := t.Sub(now)
	if d <= 0 {
		return "已重置"
	}
	mins := int(math.Round(d.Minutes()))
	if mins <= 0 {
		return "已重置"
	}
	if mins < 1440 {
		if mins >= 60 {
			return fmt.Sprintf("還有 %dh %dm（%s）", mins/60, mins%60, t.Format("15:04"))
		}
		return fmt.Sprintf("還有 %dm（%s）", mins, t.Format("15:04"))
	}
	wd := []string{"日", "一", "二", "三", "四", "五", "六"}[t.Weekday()]
	return fmt.Sprintf("週%s %s", wd, t.Format("15:04"))
}

func progressBar(pct, width int) string {
	p := max(0, min(100, pct))
	filled := int(math.Round(float64(p) / 100 * float64(width)))
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func statusPools(d summary) []statusPool {
	pools := []statusPool{{Name: "Claude", ShortName: "Claude", Limits: d.Limits}}
	for _, o := range d.Others {
		short := o.Name
		if o.Models != nil && *o.Models != "" {
			short = *o.Models
		}
		pools = append(pools, statusPool{
			Name:      o.Name,
			ShortName: short,
			Models:    o.Models,
			Plan:      o.Plan,
			Limits:    o.Limits,
		})
	}
	return pools
}

func titlePlan(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	return string(unicode.ToUpper(r[0])) + string(r[1:])
}

func limitCacheAgeMin(ls []limit, generated time.Time) int {
	if generated.IsZero() {
		return 0
	}
	oldest := 0
	for _, x := range ls {
		if x.At == "" {
			continue
		}
		if at, ok := parseTimestamp(x.At); ok {
			mins := int(math.Round(generated.Sub(at).Minutes()))
			if mins > oldest {
				oldest = mins
			}
		}
	}
	if oldest >= 10 {
		return oldest
	}
	return 0
}

func statusPoolHeading(p statusPool) string {
	h := p.Name
	if p.Models != nil && *p.Models != "" {
		h += "・" + *p.Models
	}
	if p.Plan != nil && *p.Plan != "" {
		h += " " + titlePlan(*p.Plan)
	}
	return h
}

func ageLabel(gen, now time.Time) (int, bool, string) {
	mins := max(0, int(math.Round(now.Sub(gen).Minutes())))
	stale := mins > 90
	switch {
	case mins < 1:
		return mins, stale, "剛剛"
	case mins < 60:
		return mins, stale, fmt.Sprintf("%d 分鐘前", mins)
	case mins < 1440:
		return mins, stale, fmt.Sprintf("%d 小時前", mins/60)
	default:
		return mins, stale, gen.In(time.Local).Format("1/2 15:04")
	}
}

func buildStatusJSON(d summary, now time.Time, provider string) statusJSONReport {
	gen, _ := time.Parse(time.RFC3339, d.Generated)
	mins, stale, _ := ageLabel(gen, now)
	rep := statusJSONReport{
		Generated:  d.Generated,
		AgeMinutes: mins,
		Stale:      stale,
		Pools:      []statusJSONPool{},
		Usage:      []statusJSONUsage{},
	}
	for _, p := range statusPools(d) {
		if !matchPool(p, provider) {
			continue
		}
		jp := statusJSONPool{Name: p.Name, Models: p.Models, Plan: p.Plan, CachedMinutes: limitCacheAgeMin(p.Limits, gen), Limits: []statusJSONLimit{}}
		for _, x := range p.Limits {
			jl := statusJSONLimit{
				Label:            x.Label,
				EffectivePercent: effectiveLimitPct(x, now),
				Resets:           x.Resets,
				ResetText:        formatReset(x, now),
			}
			if p, ok := pacePercent(x, now); ok {
				jl.PacePercent = ptr(p)
			}
			if x.Resets != nil {
				if t, ok := parseTimestamp(*x.Resets); ok {
					rm := max(0, int(math.Round(t.Sub(now).Minutes())))
					jl.ResetInMinutes = ptr(rm)
				}
			}
			jp.Limits = append(jp.Limits, jl)
		}
		rep.Pools = append(rep.Pools, jp)
	}
	if provider == "" || provider == "claude" {
		claudeSaved := max(0.0, round(d.CostNoCacheUSD-d.CostUSD, 2))
		claudeLife := d.Lifetime
		claudeStreak := int64(d.Streak)
		rep.Usage = append(rep.Usage, statusJSONUsage{
			Provider:       "Claude",
			Last30Tokens:   d.Last30.Total,
			Last30Actual:   ptr(d.Last30.Actual),
			LatestDate:     d.Range[1],
			LatestTokens:   d.Today.Total,
			LifetimeTokens: &claudeLife,
			StreakDays:     &claudeStreak,
			CostUSD:        ptr(d.CostUSD),
			CacheSavedUSD:  ptr(claudeSaved),
		})
	}
	if d.Codex != nil && (provider == "" || provider == "codex") {
		var last30 int64
		var latestDate string
		var latestTok int64
		n := len(d.Codex.Daily)
		for _, item := range d.Codex.Daily[max(0, n-30):] {
			if v, ok := item[1].(float64); ok {
				last30 += int64(v)
			}
		}
		if n > 0 {
			latestDate, _ = d.Codex.Daily[n-1][0].(string)
			if v, ok := d.Codex.Daily[n-1][1].(float64); ok {
				latestTok = int64(v)
			}
		}
		rep.Usage = append(rep.Usage, statusJSONUsage{
			Provider:       "Codex",
			Last30Tokens:   last30,
			LatestDate:     latestDate,
			LatestTokens:   latestTok,
			LifetimeTokens: d.Codex.Lifetime,
			StreakDays:     d.Codex.Streak,
		})
	}
	if d.Antigravity != nil && (provider == "" || provider == "antigravity") {
		agySaved := max(0.0, round(d.Antigravity.CostNoCacheUSD-d.Antigravity.CostUSD, 2))
		agyLife := d.Antigravity.Lifetime
		agyStreak := int64(d.Antigravity.Streak)
		rep.Usage = append(rep.Usage, statusJSONUsage{
			Provider:       "Antigravity",
			Last30Tokens:   d.Antigravity.Last30.Total,
			Last30Actual:   ptr(d.Antigravity.Last30.Actual),
			LatestDate:     d.Range[1],
			LatestTokens:   d.Antigravity.Today.Total,
			LifetimeTokens: &agyLife,
			StreakDays:     &agyStreak,
			CostUSD:        ptr(d.Antigravity.CostUSD),
			CacheSavedUSD:  ptr(agySaved),
		})
	}
	if provider == "" {
		var totalCost, totalSaved float64
		hasCost := false
		for _, u := range rep.Usage {
			if u.CostUSD != nil {
				totalCost += *u.CostUSD
				hasCost = true
			}
			if u.CacheSavedUSD != nil {
				totalSaved += *u.CacheSavedUSD
			}
		}
		if hasCost {
			rep.TotalCostUSD = ptr(round(totalCost, 2))
			rep.TotalCacheSavedUSD = ptr(round(totalSaved, 2))
		}
	}
	return rep
}

func isWideRune(r rune) bool {
	return (r >= 0x1100 && r <= 0x115F) ||
		(r >= 0x2E80 && r <= 0x9FFF) ||
		(r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE10 && r <= 0xFE6F) ||
		(r >= 0xFF00 && r <= 0xFF60) ||
		(r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x20000 && r <= 0x3FFFD)
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		if isWideRune(r) {
			w += 2
		} else {
			w++
		}
	}
	return w
}

func padRight(s string, width int) string {
	pad := width - displayWidth(s)
	if pad <= 0 {
		return s
	}
	return s + strings.Repeat(" ", pad)
}

func formatStatus(d summary, now time.Time, provider string, compact, useColor bool) string {
	paint := func(code, s string) string {
		if !useColor || code == "" {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	pctCode := func(p int) string {
		switch {
		case p >= 80:
			return "31"
		case p >= 50:
			return "33"
		default:
			return "32"
		}
	}

	gen, _ := time.Parse(time.RFC3339, d.Generated)
	_, stale, ageText := ageLabel(gen, now)

	if compact {
		var parts []string
		for _, p := range statusPools(d) {
			if !matchPool(p, provider) {
				continue
			}
			ls := p.Limits
			if p.Name == "Claude" {
				var main []limit
				for _, x := range ls {
					if !strings.HasPrefix(x.Label, "每週 ") {
						main = append(main, x)
					}
				}
				ls = main
			}
			if len(ls) == 0 {
				continue
			}
			var vals []string
			for _, x := range ls[:min(2, len(ls))] {
				pct := effectiveLimitPct(x, now)
				vals = append(vals, paint(pctCode(pct), fmt.Sprintf("%d%%", pct)))
			}
			parts = append(parts, p.ShortName+" "+strings.Join(vals, "/"))
		}
		prefix := ""
		if stale {
			prefix = paint("33", "[舊]") + " "
		}
		if len(parts) == 0 {
			return prefix + "無額度資料\n"
		}
		return prefix + strings.Join(parts, " · ") + "\n"
	}

	var b strings.Builder
	stamp := gen.In(time.Local).Format("1/2 15:04")
	head := fmt.Sprintf("AI 用量狀態  %s（%s）", ageText, stamp)
	if stale {
		head += "  " + paint("33", "⚠ 資料已超過 90 分鐘未更新")
	}
	b.WriteString(paint("1", head) + "\n\n")

	b.WriteString(paint("1", "方案額度") + "\n")
	poolCount := 0
	for _, p := range statusPools(d) {
		if !matchPool(p, provider) {
			continue
		}
		poolCount++
		title := statusPoolHeading(p)
		cacheAge := limitCacheAgeMin(p.Limits, gen)
		if len(p.Limits) == 0 {
			fmt.Fprintf(&b, "  %s %s\n", padRight(title, 24), paint("2", "這次沒讀到額度"))
			continue
		}
		for i, x := range p.Limits {
			nameCol := ""
			if i == 0 {
				nameCol = title
			}
			pct := effectiveLimitPct(x, now)
			bar := paint(pctCode(pct), progressBar(pct, 10))
			pctStr := paint(pctCode(pct), fmt.Sprintf("%3d%%", pct))
			line := fmt.Sprintf("  %s %s %s %s  %s", padRight(nameCol, 24), padRight(x.Label, 11), pctStr, bar, paint("2", formatReset(x, now)))
			if pace, ok := pacePercent(x, now); ok && pace >= 100 {
				line += "  " + paint("31", fmt.Sprintf("⚠ 照這速度約 %d%%", pace))
			}
			if i == 0 && cacheAge > 0 {
				line += "  " + paint("33", fmt.Sprintf("（快取 %d 分鐘前）", cacheAge))
			}
			b.WriteString(line + "\n")
		}
	}
	if poolCount == 0 {
		fmt.Fprintf(&b, "  %s\n", paint("2", "目前沒有這個工具的額度資料"))
	}

	b.WriteString("\n" + paint("1", "用量與估價（近 30 天）") + "\n")
	if provider == "" || provider == "claude" {
		col30 := fmt.Sprintf("%s（實際 %s）", largeCount(float64(d.Last30.Total)), largeCount(float64(d.Last30.Actual)))
		colDay := fmt.Sprintf("今天 %s", largeCount(float64(d.Today.Total)))
		colLife := fmt.Sprintf("累計 %s", largeCount(float64(d.Lifetime)))
		colStreak := fmt.Sprintf("連續 %d 天", d.Streak)
		fmt.Fprintf(&b, "  %s %s %s %s %s 估價 $%.0f（省 $%.0f）\n",
			padRight("Claude", 13), padRight(col30, 25), padRight(colDay, 16), padRight(colLife, 15), padRight(colStreak, 12),
			d.CostUSD, max(0.0, d.CostNoCacheUSD-d.CostUSD))
	}

	if provider == "" || provider == "codex" {
		if d.Codex == nil {
			if provider == "codex" {
				fmt.Fprintf(&b, "  %s %s\n", padRight("Codex", 13), paint("2", "還沒有每日紀錄"))
			}
		} else if len(d.Codex.Daily) == 0 {
			fmt.Fprintf(&b, "  %s %s\n", padRight("Codex", 13), paint("2", "還沒有每日紀錄"))
		} else {
			var last30 float64
			n := len(d.Codex.Daily)
			for _, item := range d.Codex.Daily[max(0, n-30):] {
				if v, ok := item[1].(float64); ok {
					last30 += v
				}
			}
			lastDate, _ := d.Codex.Daily[n-1][0].(string)
			lastTok, _ := d.Codex.Daily[n-1][1].(float64)
			dayLabel := "最新"
			if lastDate == d.Range[1] {
				dayLabel = "今天"
			} else if t, err := time.Parse(dateLayout, lastDate); err == nil {
				dayLabel = t.Format("1/2")
			}
			life := "–"
			if d.Codex.Lifetime != nil {
				life = largeCount(float64(*d.Codex.Lifetime))
			}
			streak := "–"
			if d.Codex.Streak != nil {
				streak = fmt.Sprintf("%d 天", *d.Codex.Streak)
			}
			col30 := largeCount(last30)
			colDay := fmt.Sprintf("%s %s", dayLabel, largeCount(lastTok))
			colLife := fmt.Sprintf("累計 %s", life)
			colStreak := fmt.Sprintf("連續 %s", streak)
			fmt.Fprintf(&b, "  %s %s %s %s %s\n",
				padRight("Codex", 13), padRight(col30, 25), padRight(colDay, 16), padRight(colLife, 15), colStreak)
		}
	}

	if provider == "" || provider == "antigravity" {
		if d.Antigravity == nil {
			if provider == "antigravity" {
				fmt.Fprintf(&b, "  %s %s\n", padRight("Antigravity", 13), paint("2", "還沒有本機紀錄"))
			}
		} else if len(d.Antigravity.Daily) == 0 {
			fmt.Fprintf(&b, "  %s %s\n", padRight("Antigravity", 13), paint("2", "還沒有本機紀錄"))
		} else {
			col30 := fmt.Sprintf("%s（實際 %s）", largeCount(float64(d.Antigravity.Last30.Total)), largeCount(float64(d.Antigravity.Last30.Actual)))
			colDay := fmt.Sprintf("今天 %s", largeCount(float64(d.Antigravity.Today.Total)))
			colLife := fmt.Sprintf("累計 %s", largeCount(float64(d.Antigravity.Lifetime)))
			colStreak := fmt.Sprintf("連續 %d 天", d.Antigravity.Streak)
			fmt.Fprintf(&b, "  %s %s %s %s %s 估價 $%.0f（省 $%.0f）\n",
				padRight("Antigravity", 13), padRight(col30, 25), padRight(colDay, 16), padRight(colLife, 15), padRight(colStreak, 12),
				d.Antigravity.CostUSD, max(0.0, d.Antigravity.CostNoCacheUSD-d.Antigravity.CostUSD))
		}
	}

	if provider == "" && d.Antigravity != nil && len(d.Antigravity.Daily) > 0 {
		totalCost := d.CostUSD + d.Antigravity.CostUSD
		totalSaved := max(0.0, d.CostNoCacheUSD-d.CostUSD) + max(0.0, d.Antigravity.CostNoCacheUSD-d.Antigravity.CostUSD)
		fmt.Fprintf(&b, "  %s 近 30 天估價 $%.0f（省 $%.0f）\n", padRight("合計", 13), totalCost, totalSaved)
	}

	return b.String()
}
