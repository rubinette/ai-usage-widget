package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// price is a model's API list price in $ per million tokens: input, 5-minute cache write, 1-hour cache write,
// cache hit, output.
type price [5]float64

// builtinPrices is the fallback when the pricing page has never been read: (input, output) per million tokens and
// the cache-hit multiplier, from the claude-api skill (2026-11-03). Cache writes cost 1.25x input for the 5-minute
// TTL and 2x for the 1-hour TTL.
var builtinPrices = map[string][3]float64{
	"claude-fable-5-2": {8, 40, 0.025}, "claude-mythos-5-2": {8, 40, 0.025}, "claude-fable-5-1": {10, 50, 0.025},
	"claude-fable-5": {10, 50, 0.1}, "claude-opus-5-5": {4, 20, 0.05}, "claude-opus-5": {5, 25, 0.1},
	"claude-opus-4-8": {5, 25, 0.1}, "claude-opus-4-7": {5, 25, 0.1}, "claude-opus-4-6": {5, 25, 0.1},
	"claude-sonnet-5-5": {2, 10, 0.05}, "claude-sonnet-5": {2, 10, 0.1}, "claude-sonnet-4-6": {3, 15, 0.1},
	"claude-haiku-5-5": {0.1, 0.5, 0.1}, "claude-haiku-4-5": {1, 5, 0.1},
}

const (
	priceURL       = "https://platform.claude.com/docs/en/about-claude/pricing.md"
	geminiPriceURL = "https://ai.google.dev/gemini-api/docs/pricing.md.txt"
)

// builtinGeminiPrices is the fallback when Google's Gemini API pricing page has never been read:
// (input, output) per million tokens and the cache-hit multiplier.
var builtinGeminiPrices = map[string][3]float64{
	"gemini-4-carbon":        {4, 20, 0.05},
	"gemini-4-argon":         {4, 20, 0.05},
	"gemini-4-neon":          {3, 15, 0.05},
	"gemini-4-hydrogen":      {1.5, 7.5, 0.05},
	"gemini-3.8-flash":       {0.75, 3.75, 0.1},
	"gemini-3.6-flash":       {0.75, 3.75, 0.1},
	"gemini-3.5-flash-lite":  {0.3, 2.5, 0.1},
	"gemini-3.1-flash-lite":  {0.25, 1.5, 0.1},
	"gemini-3.1-pro-preview": {2, 12, 0.1},
	"gemini-3-flash-preview": {0.5, 3, 0.1},
	"gemini-2.5-pro":         {1.25, 10, 0.1},
	"gemini-2.5-flash":       {0.3, 2.5, 0.1},
	"gemini-2.5-flash-lite":  {0.1, 0.4, 0.1},
}

type prices struct {
	base, long    map[string]price
	longAt        int64 // legacy fallback threshold when long_thresholds lacks the model
	longAtByModel map[string]int64
	meta          priceMeta
}

func (p prices) thresholdFor(id string) int64 {
	if t := p.longAtByModel[id]; t > 0 {
		return t
	}
	return p.longAt
}

// priceMeta says where the prices came from, for the cost page.
type priceMeta struct {
	Source  string  `json:"source"` // "official" or "builtin"
	Fetched *string `json:"fetched"`
	Error   *string `json:"error"`
}

// priceCache is api-prices.json or gemini-prices.json.
type priceCache struct {
	Attempted      string           `json:"attempted,omitempty"`
	Fetched        string           `json:"fetched,omitempty"`
	Source         string           `json:"source,omitempty"`
	Prices         map[string]price `json:"prices,omitempty"`
	Long           map[string]price `json:"long,omitempty"`
	LongThreshold  int64            `json:"long_threshold,omitempty"`
	LongThresholds map[string]int64 `json:"long_thresholds,omitempty"`
	Error          *string          `json:"error"`
}

// loadPrices reads Anthropic's pricing page at most once a day and keeps it in api-prices.json.
func loadPrices(e env) prices {
	return loadCachedPrices(e, "api-prices.json", priceURL, builtinPrices, [2]float64{1.25, 2}, parsePrices)
}

// loadGeminiPrices reads Google's Gemini API pricing page at most once a day and keeps it in gemini-prices.json.
func loadGeminiPrices(e env) prices {
	return loadCachedPrices(e, "gemini-prices.json", geminiPriceURL, builtinGeminiPrices, [2]float64{1, 1}, func(md string) (map[string]price, map[string]price, map[string]int64) {
		return parseGeminiPrices(md, e.now)
	})
}

// loadCachedPrices reads a pricing page at most once a day (once an hour after a failure) and keeps it in cacheName.
// Without the page it keeps the last good prices; builtin fills in models they lack.
func loadCachedPrices(e env, cacheName, url string, builtin map[string][3]float64, cacheWriteMult [2]float64, parse func(string) (map[string]price, map[string]price, map[string]int64)) prices {
	path := filepath.Join(e.state, cacheName)
	var cache priceCache
	if b, err := os.ReadFile(path); err == nil {
		decode(b, &cache)
	}
	age := func(s string) time.Duration {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return 1<<63 - 1
		}
		return e.now.Sub(t)
	}
	if e.fetchPrices && age(cache.Fetched) > 24*time.Hour && age(cache.Attempted) > time.Hour {
		cache.Attempted = e.now.Format(secondsLayout)
		md, err := fetchURL(url)
		base, long, thresholds := parse(md)
		switch {
		case err != nil: // offline, timeout, page moved: keep the last good prices
			cache.Error = ptr(prefix(err.Error(), 200))
		case len(base) < 5:
			cache.Error = ptr(fmt.Sprintf("the pricing table could not be read (%d models)", len(base)))
		default:
			var maxT int64
			for _, v := range thresholds {
				if v > maxT {
					maxT = v
				}
			}
			cache.Fetched, cache.Source, cache.Prices, cache.Long, cache.LongThreshold, cache.LongThresholds, cache.Error =
				cache.Attempted, url, base, long, maxT, thresholds, nil
		}
		if b, err := json.MarshalIndent(cache, "", " "); err == nil {
			_ = writeAtomic(path, b, 0o644)
		}
	}
	p := prices{base: map[string]price{}, long: cache.Long, longAt: cache.LongThreshold, longAtByModel: cache.LongThresholds,
		meta: priceMeta{Source: "builtin", Error: cache.Error}}
	for k, v := range builtin {
		in, out, hit := v[0], v[1], v[2]
		p.base[k] = price{in, in * cacheWriteMult[0], in * cacheWriteMult[1], in * hit, out}
	}
	for k, v := range cache.Prices {
		p.base[k] = v
	}
	if len(cache.Prices) > 0 {
		p.meta.Source = "official"
	}
	if cache.Fetched != "" {
		p.meta.Fetched = ptr(cache.Fetched)
	}
	return p
}

func ptr[T any](v T) *T { return &v }

// fetchURL downloads url with the system's curl, which keeps an HTTP client out of this program
// and halves its size.
var fetchURL = func(url string) (string, error) {
	b, err := exec.Command("curl", "-fsS", "-L", "--max-time", "15", "-A", "ai-usage-widget", url).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = errors.New(strings.TrimSpace(string(exit.Stderr)))
	}
	return string(b), err
}

var (
	modelNameRe        = regexp.MustCompile(`^Claude ([A-Za-z]+) (\d+(?:\.\d+)?)\b`)
	claudeSuffixRe     = regexp.MustCompile(`-\d{8}$|\[[^\]]+\]$`)
	perMTokRe          = regexp.MustCompile(`\$([\d.,]+)\s*/\s*MTok`)
	longRe             = regexp.MustCompile(`prompts over ([\d,]+) tokens`)
)

// parsePrices reads the model table on the pricing page: model, input, 5m cache write, 1h cache write, cache hit,
// output ($/MTok). A row for "prompts over N tokens" goes to long, with N recorded per model.
func parsePrices(md string) (base, long map[string]price, thresholds map[string]int64) {
	base, long, thresholds = map[string]price{}, map[string]price{}, map[string]int64{}
	_, section, ok := strings.Cut(md, "## Model pricing")
	if !ok {
		return base, long, thresholds
	}
	section, _, _ = strings.Cut(section, "\n## ")
rows:
	for _, line := range strings.Split(section, "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if len(cells) != 6 {
			continue
		}
		name := modelNameRe.FindStringSubmatch(cells[0])
		if name == nil {
			continue
		}
		var p price
		for i, c := range cells[1:] {
			v := perMTokRe.FindStringSubmatch(c)
			if v == nil {
				continue rows
			}
			f, err := strconv.ParseFloat(strings.ReplaceAll(v[1], ",", ""), 64)
			if err != nil {
				continue rows
			}
			p[i] = f
		}
		in, w5, w1, hit, out := p[0], p[1], p[2], p[3], p[4]
		if !(0 < hit && hit <= in && in <= w5 && w5 <= w1 && in <= out) {
			continue
		}
		id := "claude-" + strings.ToLower(name[1]) + "-" + strings.ReplaceAll(name[2], ".", "-")
		if over := longRe.FindStringSubmatch(cells[0]); over != nil {
			long[id] = p
			if n, err := strconv.ParseInt(strings.ReplaceAll(over[1], ",", ""), 10, 64); err == nil && n > 0 {
				thresholds[id] = n
			}
		} else {
			base[id] = p
		}
	}
	return base, long, thresholds
}

var (
	geminiIDRe         = regexp.MustCompile(`id="([^"]+)"`)
	geminiRowSepRe     = regexp.MustCompile(`(?m)^\s*---\s*$`)
	geminiColSepRe     = regexp.MustCompile(`(?m)^\s*\*\s+`)
	geminiDollarRe     = regexp.MustCompile(`\$([\d.,]+)`)
	geminiStartRe      = regexp.MustCompile(`starting ([A-Z][a-z]+ \d{1,2}, \d{4})`)
	geminiLongThreshRe = regexp.MustCompile(`>\s*([\d,]+)\s*k\b`)
	geminiTierSuffixes = []string{"-xhigh", "-high", "-medium", "-low", "-minimal", "-tiered"}
)

// parseGeminiPrices reads the Standard paid-tier tables from ai.google.dev/gemini-api/docs/pricing.md.txt.
// Scheduled "starting <Date>" prices take effect on or after now.
func parseGeminiPrices(md string, now time.Time) (base, long map[string]price, thresholds map[string]int64) {
	base, long, thresholds = map[string]price{}, map[string]price{}, map[string]int64{}
	for _, sec := range strings.Split("\n"+md, "\n## ")[1:] {
		head, body, ok := strings.Cut(sec, "\n")
		if !ok {
			continue
		}
		m := geminiIDRe.FindStringSubmatch(head)
		if m == nil || !strings.HasPrefix(m[1], "gemini-") {
			continue
		}
		id := m[1]
		if _, after, ok := strings.Cut(body, `{% tab title="Standard" %}`); ok {
			body, _, _ = strings.Cut(after, `{% /tab %}`)
		}
		_, tbl, ok := strings.Cut(body, `{% table %}`)
		if !ok {
			continue
		}
		tbl, _, _ = strings.Cut(tbl, `{% /table %}`)
		rows := geminiRowSepRe.Split(tbl, -1)
		if len(rows) < 2 {
			continue
		}
		var inBase, outBase, hitBase float64
		var inLong, outLong, hitLong float64
		var lt int64
		var hasIn, hasOut, hasHit bool
		for _, row := range rows[1:] {
			cols := geminiColSepRe.Split(strings.TrimSpace(row), -1)
			if len(cols) > 0 && cols[0] == "" {
				cols = cols[1:]
			}
			if len(cols) < 3 {
				continue
			}
			feat, paid := strings.TrimSpace(cols[0]), strings.TrimSpace(cols[2])
			var t int64
			switch {
			case strings.HasPrefix(feat, "Input price"):
				inBase, inLong, t, hasIn = parseGeminiCell(paid, now)
			case strings.HasPrefix(feat, "Output price"):
				outBase, outLong, t, hasOut = parseGeminiCell(paid, now)
			case strings.HasPrefix(feat, "Context caching price"):
				hitBase, hitLong, t, hasHit = parseGeminiCell(paid, now)
			}
			if t > lt {
				lt = t
			}
		}
		if hasIn && hasOut && hasHit && 0 < hitBase && hitBase <= inBase && inBase <= outBase {
			base[id] = price{inBase, inBase, inBase, hitBase, outBase}
			if 0 < hitLong && hitLong <= inLong && inLong <= outLong && lt > 0 {
				long[id] = price{inLong, inLong, inLong, hitLong, outLong}
				thresholds[id] = lt
			}
		}
	}
	return base, long, thresholds
}

func parseGeminiCell(cell string, now time.Time) (base, long float64, longThreshold int64, ok bool) {
	nowDay := now.Format(dateLayout)
	var hasBase, hasLong bool
	var bestBaseStart, bestLongStart string
	for _, line := range strings.Split(cell, "\n") {
		low := strings.ToLower(line)
		if strings.Contains(low, "storage price") ||
			strings.Contains(low, "per image") ||
			strings.Contains(low, "per 10s") ||
			strings.Contains(low, "/min") ||
			(strings.Contains(low, "(audio)") && !strings.Contains(low, "text")) {
			continue
		}
		m := geminiDollarRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
		if err != nil {
			continue
		}
		startDay := ""
		if sm := geminiStartRe.FindStringSubmatch(line); sm != nil {
			dt, err := time.Parse("January 2, 2006", sm[1])
			if err != nil || nowDay < dt.Format(dateLayout) {
				continue
			}
			startDay = dt.Format(dateLayout)
		}
		var thresh int64
		if tm := geminiLongThreshRe.FindStringSubmatch(low); tm != nil {
			if n, err := strconv.ParseInt(strings.ReplaceAll(tm[1], ",", ""), 10, 64); err == nil && n > 0 {
				thresh = n * 1000
			}
		}
		if thresh > 0 {
			if !hasLong || (startDay != "" && startDay >= bestLongStart) {
				long = v
				longThreshold = thresh
				hasLong = true
				bestLongStart = startDay
			}
		} else if !hasBase || (startDay != "" && startDay >= bestBaseStart) {
			base = v
			hasBase = true
			bestBaseStart = startDay
		}
	}
	return base, long, longThreshold, hasBase
}

func normalizeClaudeModel(model string) string {
	for {
		trimmed := claudeSuffixRe.ReplaceAllString(model, "")
		if trimmed == model {
			return model
		}
		model = trimmed
	}
}

func lookupClaudePrice(model string, promptTokens int64, p prices) (price, bool) {
	resolve := func(id string) (price, bool) {
		base, ok := p.base[id]
		if !ok {
			return price{}, false
		}
		thresh := p.thresholdFor(id)
		if long, ok := p.long[id]; ok && thresh > 0 && promptTokens > thresh {
			return long, true
		}
		return base, true
	}
	if pr, ok := resolve(model); ok {
		return pr, true
	}
	norm := normalizeClaudeModel(model)
	if norm != model {
		return resolve(norm)
	}
	return price{}, false
}

func normalizeGeminiModel(model string) string {
	for {
		trimmed := false
		for _, s := range geminiTierSuffixes {
			if strings.HasSuffix(model, s) {
				model = strings.TrimSuffix(model, s)
				trimmed = true
				break
			}
		}
		if !trimmed {
			return model
		}
	}
}

func lookupAgyPrice(model string, promptTokens int64, gp, cp prices) (norm string, pr price, ok bool) {
	resolve := func(id string, p prices) (price, bool) {
		base, ok := p.base[id]
		if !ok {
			return price{}, false
		}
		thresh := p.thresholdFor(id)
		if long, ok := p.long[id]; ok && thresh > 0 && promptTokens > thresh {
			return long, true
		}
		return base, true
	}
	if pr, ok := resolve(model, gp); ok {
		return model, pr, true
	}
	norm = normalizeGeminiModel(model)
	if pr, ok := resolve(norm, gp); ok {
		return norm, pr, true
	}
	if strings.HasPrefix(model, "claude-") {
		if pr, ok := lookupClaudePrice(model, promptTokens, cp); ok {
			return normalizeClaudeModel(model), pr, true
		}
		if pr, ok := lookupClaudePrice(norm, promptTokens, cp); ok {
			return normalizeClaudeModel(norm), pr, true
		}
	}
	return norm, price{}, false
}
