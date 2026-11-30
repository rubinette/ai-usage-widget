package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const lastGoodMaxAge = 60 * time.Minute

type lastGoodCache struct {
	Limits   []limit           `json:"limits,omitempty"`
	LimitsAt string            `json:"limits_at,omitempty"`
	Others   []otherPlan       `json:"others,omitempty"`
	OthersAt map[string]string `json:"others_at,omitempty"`
	Codex    *codexUsage       `json:"codex,omitempty"`
	CodexAt  string            `json:"codex_at,omitempty"`
}

// applyLastGood preserves the previous valid limits and Codex usage for up to lastGoodMaxAge when a transient CLI
// failure (such as waking from sleep before networking settles) returns empty data. Uninstalled CLIs are never
// resurrected from cache.
func applyLastGood(e env, limits []limit, others []otherPlan, codex *codexUsage) ([]limit, []otherPlan, *codexUsage) {
	if e.state == "" {
		return limits, others, codex
	}
	path := filepath.Join(e.state, "last-good.json")
	var cache lastGoodCache
	if b, err := os.ReadFile(path); err == nil {
		decode(b, &cache)
	}
	if cache.OthersAt == nil {
		cache.OthersAt = map[string]string{}
	}

	fresh := func(ts string) bool {
		t, ok := parseTimestamp(ts)
		if !ok {
			return false
		}
		age := e.now.Sub(t)
		return age >= 0 && age <= lastGoodMaxAge
	}

	nowStr := e.now.Format(secondsLayout)
	dirty := false

	if len(limits) > 0 {
		cache.Limits = limits
		cache.LimitsAt = nowStr
		dirty = true
	} else if findCLI(e.home, "claude") != "" && len(cache.Limits) > 0 && fresh(cache.LimitsAt) {
		limits = cache.Limits
		fmt.Fprintf(os.Stderr, "last_good: keeping cached Claude limits from %s\n", cache.LimitsAt)
	}

	var order []string
	byName := map[string][]otherPlan{}
	for _, o := range others {
		if !slices.Contains(order, o.Name) {
			order = append(order, o.Name)
		}
		byName[o.Name] = append(byName[o.Name], o)
	}
	cachedByName := map[string][]otherPlan{}
	for _, o := range cache.Others {
		cachedByName[o.Name] = append(cachedByName[o.Name], o)
	}

	hasAnyLimits := func(ps []otherPlan) bool {
		for _, p := range ps {
			if len(p.Limits) > 0 {
				return true
			}
		}
		return false
	}

	mergedOthers := make([]otherPlan, 0, len(others))
	var nextOthers []otherPlan
	nextOthersAt := map[string]string{}
	for _, name := range order {
		freshList := byName[name]
		if hasAnyLimits(freshList) {
			mergedOthers = append(mergedOthers, freshList...)
			nextOthers = append(nextOthers, freshList...)
			nextOthersAt[name] = nowStr
			dirty = true
			continue
		}
		cachedList := cachedByName[name]
		if hasAnyLimits(cachedList) && fresh(cache.OthersAt[name]) {
			mergedOthers = append(mergedOthers, cachedList...)
			nextOthers = append(nextOthers, cachedList...)
			nextOthersAt[name] = cache.OthersAt[name]
			fmt.Fprintf(os.Stderr, "last_good: keeping cached %s limits from %s\n", name, cache.OthersAt[name])
		} else {
			mergedOthers = append(mergedOthers, freshList...)
		}
	}
	cache.Others = nextOthers
	cache.OthersAt = nextOthersAt

	codexPresent := slices.Contains(order, "ChatGPT")
	if codex != nil {
		cache.Codex = codex
		cache.CodexAt = nowStr
		dirty = true
	} else if codexPresent && cache.Codex != nil && fresh(cache.CodexAt) {
		codex = cache.Codex
		fmt.Fprintf(os.Stderr, "last_good: keeping cached Codex usage from %s\n", cache.CodexAt)
	}

	if dirty {
		if b, err := json.MarshalIndent(cache, "", " "); err == nil && os.WriteFile(path+".tmp", b, 0o644) == nil {
			os.Rename(path+".tmp", path)
		}
	}
	return limits, mergedOthers, codex
}
