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

const priceURL = "https://platform.claude.com/docs/en/about-claude/pricing.md"

type prices struct {
	base, long map[string]price
	longAt     int64 // a request whose prompt is over this many tokens is charged the long price; 0 = never
	meta       priceMeta
}

// priceMeta says where the prices came from, for the cost page.
type priceMeta struct {
	Source  string  `json:"source"` // "official" or "builtin"
	Fetched *string `json:"fetched"`
	Error   *string `json:"error"`
}

// priceCache is api-prices.json.
type priceCache struct {
	Attempted     string           `json:"attempted,omitempty"`
	Fetched       string           `json:"fetched,omitempty"`
	Source        string           `json:"source,omitempty"`
	Prices        map[string]price `json:"prices,omitempty"`
	Long          map[string]price `json:"long,omitempty"`
	LongThreshold int64            `json:"long_threshold,omitempty"`
	Error         *string          `json:"error"`
}

// loadPrices reads the pricing page at most once a day (once an hour after a failure) and keeps it in
// api-prices.json. Without the page it keeps the last good prices; the built-in table fills in models they lack.
func loadPrices(e env) prices {
	path := filepath.Join(e.state, "api-prices.json")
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
		md, err := fetchPricing()
		base, long, threshold := parsePrices(md)
		switch {
		case err != nil: // offline, timeout, page moved: keep the last good prices
			cache.Error = ptr(prefix(err.Error(), 200))
		case len(base) < 5:
			cache.Error = ptr(fmt.Sprintf("the pricing table could not be read (%d models)", len(base)))
		default:
			cache.Fetched, cache.Source, cache.Prices, cache.Long, cache.LongThreshold, cache.Error =
				cache.Attempted, priceURL, base, long, threshold, nil
		}
		if b, err := json.MarshalIndent(cache, "", " "); err == nil && os.WriteFile(path+".tmp", b, 0o644) == nil {
			os.Rename(path+".tmp", path)
		}
	}
	p := prices{base: map[string]price{}, long: cache.Long, longAt: cache.LongThreshold,
		meta: priceMeta{Source: "builtin", Error: cache.Error}}
	for k, v := range builtinPrices {
		in, out, hit := v[0], v[1], v[2]
		p.base[k] = price{in, in * 1.25, in * 2, in * hit, out}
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

// fetchPricing downloads the pricing page with the system's curl, which keeps an HTTP client out of this program
// and halves its size.
func fetchPricing() (string, error) {
	b, err := exec.Command("curl", "-fsS", "-L", "--max-time", "15", "-A", "claude-usage-widget", priceURL).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = errors.New(strings.TrimSpace(string(exit.Stderr)))
	}
	return string(b), err
}

var (
	modelNameRe = regexp.MustCompile(`^Claude ([A-Za-z]+) (\d+(?:\.\d+)?)\b`)
	perMTokRe   = regexp.MustCompile(`\$([\d.,]+)\s*/\s*MTok`)
	longRe      = regexp.MustCompile(`prompts over ([\d,]+) tokens`)
)

// parsePrices reads the model table on the pricing page: model, input, 5m cache write, 1h cache write, cache hit,
// output ($/MTok). A row for "prompts over N tokens" goes to long, with N as the threshold.
func parsePrices(md string) (base, long map[string]price, threshold int64) {
	base, long = map[string]price{}, map[string]price{}
	_, section, ok := strings.Cut(md, "## Model pricing")
	if !ok {
		return base, long, 0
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
			threshold, _ = strconv.ParseInt(strings.ReplaceAll(over[1], ",", ""), 10, 64)
		} else {
			base[id] = p
		}
	}
	return base, long, threshold
}
