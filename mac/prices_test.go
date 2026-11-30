package main

import (
	"reflect"
	"testing"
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
