package main

import (
	"reflect"
	"testing"
	"time"
)

func TestParsePrices(t *testing.T) {
	md := `# Pricing

| Model | Base Input Tokens | 5m Cache Writes | 1h Cache Writes | Cache Hits & Refreshes | Output Tokens |
|---|---|---|---|---|---|
| Claude Opus 5.5 | $4 / MTok | $5 / MTok | $8 / MTok | $0.20 / MTok | $20 / MTok |
| Claude Haiku 5.5 | $0.10 / MTok | $0.125 / MTok | $0.20 / MTok | $0.01 / MTok | $0.50 / MTok |
| Claude Haiku 5.5 (prompts over 100,000 tokens) | $0.20 / MTok | $0.25 / MTok | $0.40 / MTok | $0.02 / MTok | $1,000 / MTok |
| Claude Sonnet 5 | $2 / MTok | $1 / MTok | $4 / MTok | $0.20 / MTok | $10 / MTok |
| Claude Sonnet 4 | $3 / MTok | $3.75 / MTok | $6 / MTok | Free | $15 / MTok |
| Claude Opus 4 | $15 / MTok | $18.75 / MTok | $30 / MTok | $1.50 / MTok |
| GPT-9 | $1 / MTok | $1 / MTok | $1 / MTok | $1 / MTok | $1 / MTok |

## Model pricing

| Model | Base Input Tokens | 5m Cache Writes | 1h Cache Writes | Cache Hits & Refreshes | Output Tokens |
|---|---|---|---|---|---|
| Claude Opus 5.5 | $4 / MTok | $5 / MTok | $8 / MTok | $0.20 / MTok | $20 / MTok |
| Claude Haiku 5.5 | $0.10 / MTok | $0.125 / MTok | $0.20 / MTok | $0.01 / MTok | $0.50 / MTok |
| Claude Haiku 5.5 (prompts over 100,000 tokens) | $0.20 / MTok | $0.25 / MTok | $0.40 / MTok | $0.02 / MTok | $1,000 / MTok |
| Claude Sonnet 5 | $2 / MTok | $1 / MTok | $4 / MTok | $0.20 / MTok | $10 / MTok |
| Claude Sonnet 4 | $3 / MTok | $3.75 / MTok | $6 / MTok | Free | $15 / MTok |
| Claude Opus 4 | $15 / MTok | $18.75 / MTok | $30 / MTok | $1.50 / MTok |
| GPT-9 | $1 / MTok | $1 / MTok | $1 / MTok | $1 / MTok | $1 / MTok |

## Batch processing

| Claude Opus 4.1 | $7.50 / MTok | $9 / MTok | $15 / MTok | $0.75 / MTok | $37.50 / MTok |
`
	base, long, threshold := parsePrices(md)
	// Only the "## Model pricing" section counts. Rows with prices out of order (Sonnet 5's write is below its input),
	// a cell without a $/MTok price, too few cells, or a name that is not "Claude <family> <version>" are dropped.
	wantBase := map[string]price{
		"claude-opus-5-5":  {4, 5, 8, 0.2, 20},
		"claude-haiku-5-5": {0.1, 0.125, 0.2, 0.01, 0.5},
	}
	wantLong := map[string]price{"claude-haiku-5-5": {0.2, 0.25, 0.4, 0.02, 1000}}
	if !reflect.DeepEqual(base, wantBase) || !reflect.DeepEqual(long, wantLong) || threshold != 100000 {
		t.Errorf("parsePrices = %v, %v, %d; want %v, %v, 100000", base, long, threshold, wantBase, wantLong)
	}
	if base, long, threshold := parsePrices("# Pricing\nno table here"); len(base)+len(long) != 0 || threshold != 0 {
		t.Errorf("a page without the section gave %v, %v, %d", base, long, threshold)
	}
}

func TestParseGeminiPrices(t *testing.T) {
	md := `# Gemini Developer API pricing

## Gemini 4 Carbon {% id="gemini-4-carbon" %}
{% tabs %}
  {% tab title="Standard" %}
  {% table %}
  * Feature
  * Free Tier
  * Paid Tier, per 1M tokens in USD

  ---

  * Input price
  * Not available
  * $2.00 through November 30, 2026.
  $4.00 starting December 1, 2026.

  ---

  * Output price (including thinking tokens)
  * Not available
  * $10.00 through November 30, 2026.
  $20.00 starting December 1, 2026.

  ---

  * Context caching price
  * Not available
  * $0.10 through November 30, 2026.
  $0.20 starting December 1, 2026.
  Implicit caching only.
  {% /table %}
  {% /tab %}
  {% tab title="Batch" %}
  {% table %}
  * Feature
  * Free Tier
  * Paid Tier
  ---
  * Input price
  * Not available
  * $1.00
  ---
  * Output price
  * Not available
  * $5.00
  ---
  * Context caching price
  * Not available
  * $0.05
  {% /table %}
  {% /tab %}
{% /tabs %}

## Gemini 4 Neon {% id="gemini-4-neon" %}
{% tabs %}
  {% tab title="Standard" %}
  {% table %}
  * Feature
  * Free Tier
  * Paid Tier
  ---
  * Input price
  * Not available
  * $3.00
  ---
  * Output price (including thinking tokens)
  * Not available
  * $15.00
  ---
  * Context caching price
  * Not available
  * $0.15
  {% /table %}
  {% /tab %}
{% /tabs %}

## Gemini 3.1 Pro Preview {% id="gemini-3.1-pro-preview" %}
{% tabs %}
  {% tab title="Standard" %}
  {% table %}
  * Feature
  * Free Tier
  * Paid Tier
  ---
  * Input price
  * Not available
  * $2.00, prompts <= 200k tokens
  $4.00, prompts > 200k tokens
  ---
  * Output price (including thinking tokens)
  * Not available
  * $12.00, prompts <= 200k tokens
  $18.00, prompts > 200k
  ---
  * Context caching price
  * Not available
  * $0.20, prompts <= 200k tokens
  $0.40, prompts > 200k
  {% /table %}
  {% /tab %}
{% /tabs %}

## Gemini 3.5 Flash-Lite {% id="gemini-3.5-flash-lite" %}
{% tabs %}
  {% tab title="Standard" %}
  {% table %}
  * Feature
  * Free Tier
  * Paid Tier
  ---
  * Input price (text, image, video)
  * Free of charge
  * $0.30 (text / image / video)
  $1.00 (audio)
  ---
  * Output price (including thinking tokens)
  * Free of charge
  * $2.50
  ---
  * Context caching price
  * Not available
  * $0.03
  $1.00 / 1,000,000 tokens per hour (storage price)
  {% /table %}
  {% /tab %}
{% /tabs %}

## Gemini 2.5 Flash Preview TTS {% id="gemini-2.5-flash-preview-tts" %}
{% tabs %}
  {% tab title="Standard" %}
  {% table %}
  * Feature
  * Free Tier
  * Paid Tier
  ---
  * Input price
  * Free
  * $0.50 (text)
  ---
  * Output price
  * Free
  * $10.00 (audio)
  {% /table %}
  {% /tab %}
{% /tabs %}

## Gemini 3.1 Flash Image {% id="gemini-3.1-flash-image" %}
{% tabs %}
  {% tab title="Standard" %}
  {% table %}
  * Feature
  * Free Tier
  * Paid Tier
  ---
  * Input price
  * Free
  * $0.25 (text)
  ---
  * Output price
  * Free
  * $0.067 per image
  {% /table %}
  {% /tab %}
{% /tabs %}

## Gemini Embedding 2 {% id="gemini-embedding-2" %}
{% tabs %}
  {% tab title="Standard" %}
  {% table %}
  * Feature
  * Free Tier
  * Paid Tier
  ---
  * Input price
  * Free
  * $0.20 (text)
  {% /table %}
  {% /tab %}
{% /tabs %}
`

	nov30 := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	base, long, threshold := parseGeminiPrices(md, nov30)
	wantBase := map[string]price{
		"gemini-4-carbon":        {2, 2, 2, 0.1, 10},
		"gemini-4-neon":          {3, 3, 3, 0.15, 15},
		"gemini-3.1-pro-preview": {2, 2, 2, 0.2, 12},
		"gemini-3.5-flash-lite":  {0.3, 0.3, 0.3, 0.03, 2.5},
	}
	wantLong := map[string]price{
		"gemini-3.1-pro-preview": {4, 4, 4, 0.4, 18},
	}
	if !reflect.DeepEqual(base, wantBase) || !reflect.DeepEqual(long, wantLong) || threshold != 200000 {
		t.Errorf("parseGeminiPrices(2026-11-30) =\n  base=%v\n  long=%v\n  threshold=%d\nwant:\n  base=%v\n  long=%v\n  threshold=200000",
			base, long, threshold, wantBase, wantLong)
	}

	dec1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	baseDec, _, _ := parseGeminiPrices(md, dec1)
	if got := baseDec["gemini-4-carbon"]; got != (price{4, 4, 4, 0.2, 20}) {
		t.Errorf("gemini-4-carbon on 2026-12-01 = %v, want {4 4 4 0.2 20}", got)
	}
}

func TestNormalizeGeminiModel(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"gemini-4-neon-xhigh", "gemini-4-neon"},
		{"gemini-4-hydrogen-tiered-xhigh", "gemini-4-hydrogen"},
		{"gemini-3.5-flash-lite", "gemini-3.5-flash-lite"},
		{"claude-opus-4-6", "claude-opus-4-6"},
	}
	for _, tc := range cases {
		if got := normalizeGeminiModel(tc.in); got != tc.want {
			t.Errorf("normalizeGeminiModel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestLookupAgyPrice(t *testing.T) {
	gp := prices{
		base:   map[string]price{"gemini-3.1-pro-preview": {2, 2, 2, 0.2, 12}},
		long:   map[string]price{"gemini-3.1-pro-preview": {4, 4, 4, 0.4, 18}},
		longAt: 200000,
	}
	cp := prices{
		base:   map[string]price{"claude-sonnet-4-6": {3, 3.75, 6, 0.3, 15}},
		long:   map[string]price{"claude-haiku-5-5": {0.2, 0.25, 0.4, 0.02, 1}},
		longAt: 100000,
	}
	cp.base["claude-haiku-5-5"] = price{0.1, 0.125, 0.2, 0.01, 0.5}

	if norm, pr, ok := lookupAgyPrice("gemini-3.1-pro-preview-xhigh", 150000, gp, cp); !ok || norm != "gemini-3.1-pro-preview" || pr[0] != 2 {
		t.Fatalf("short gemini = (%q, %v, %v)", norm, pr, ok)
	}
	if norm, pr, ok := lookupAgyPrice("gemini-3.1-pro-preview-xhigh", 250000, gp, cp); !ok || norm != "gemini-3.1-pro-preview" || pr[0] != 4 {
		t.Fatalf("long gemini = (%q, %v, %v)", norm, pr, ok)
	}
	if norm, pr, ok := lookupAgyPrice("claude-sonnet-4-6-high", 50000, gp, cp); !ok || norm != "claude-sonnet-4-6" || pr[0] != 3 {
		t.Fatalf("tiered claude = (%q, %v, %v)", norm, pr, ok)
	}
	if norm, pr, ok := lookupAgyPrice("claude-haiku-5-5-high", 150000, gp, cp); !ok || norm != "claude-haiku-5-5" || pr[0] != 0.2 {
		t.Fatalf("long tiered claude = (%q, %v, %v)", norm, pr, ok)
	}
	if _, _, ok := lookupAgyPrice("unknown-model", 1000, gp, cp); ok {
		t.Fatal("expected unknown model to return ok=false")
	}
}
