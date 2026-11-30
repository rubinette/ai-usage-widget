package main

// Claude token usage from local Claude Code transcripts (~/.claude/projects/**/*.jsonl).
//
// usage-daily.csv has one row per local day, model and app (Claude Desktop's Code tab or the CLI) with input
// (uncached), output, cache_write, cache_read and the number of replies. Each reply is counted once (the same message
// id and request id can appear on several lines). Desktop chat conversations are kept on Claude's servers and are not
// in these files.

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const widgetScript = "Claude Token 用量.js"

// The pages that get a script of their own; the main script is the usage page.
var pages = []string{"趣味", "更多", "狀態", "寵物", "額度", "各家", "Codex", "Antigravity", "日曆", "洞察", "速度", "費用"}

func export(e env) error {
	p := loadPrices(e)
	s := newScan(e, p)
	for _, path := range transcripts(s.root) {
		if err := s.file(path); err != nil {
			return err
		}
	}
	ledger := filepath.Join(e.state, "usage-daily.csv")
	if err := mergeLedger(ledger, &s.rows); err != nil {
		return err
	}
	if err := writeLedger(ledger, &s.rows); err != nil {
		return err
	}
	agyUsage, err := exportAntigravity(e)
	if err != nil {
		return err
	}
	if info, err := os.Stat(e.widget); err == nil && info.IsDir() {
		if err := inTime(func() error { return copyScripts(e) }); err != nil {
			return err
		}
		sum := summarize(e, s, p.meta)
		sum.Live, sum.RemoteSessions = liveSessions(e)
		sum.Limits = planLimits(e)
		sum.Others, sum.Codex = otherPlans(e)
		sum.Antigravity = agyUsage
		sum.Heartbeat = readHeartbeat(e.state)
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(sum); err != nil {
			return err
		}
		// Written in place, never renamed onto: see inTime.
		if err := inTime(func() error {
			return os.WriteFile(filepath.Join(e.widget, "claude-usage.json"), b.Bytes(), 0o644)
		}); err != nil {
			return err
		}
	}
	fmt.Println(ledger, len(s.rows.keys), "rows", len(s.seen), "replies", "generated", e.now.Format(secondsLayout))
	return nil
}

// inTime runs f, which opens files in Scriptable's iCloud Drive folder, and exits if it is still blocked after two
// minutes, so a hang becomes a failed run instead of a stuck job. Under launchd the first such open waits for the
// user to allow this program access to another app's iCloud Drive files (macOS asks once, in a dialog); opening or
// renaming onto a file there that an interactive shell created can also block indefinitely.
func inTime(f func() error) error {
	t := time.AfterFunc(2*time.Minute, func() {
		fmt.Fprintln(os.Stderr, "寫入 Scriptable 的 iCloud 資料夾卡住超過 2 分鐘。第一次安裝時 macOS 會跳出視窗，"+
			"詢問是否允許 claude-usage-widget 取用 iCloud 雲碟的檔案，請按「允許」；之後下一次匯出（5 分鐘內）就會成功。")
		os.Exit(1)
	})
	defer t.Stop()
	return f()
}

// ordered is a map that remembers insertion order, so rankings keep equal values in the order their keys first
// appeared in the transcripts.
type ordered[K comparable, V any] struct {
	keys []K
	m    map[K]*V
}

func (o *ordered[K, V]) at(k K) *V {
	if v, ok := o.m[k]; ok {
		return v
	}
	if o.m == nil {
		o.m = map[K]*V{}
	}
	v := new(V)
	o.m[k] = v
	o.keys = append(o.keys, k)
	return v
}

// top returns up to n keys by descending score, ties in insertion order.
func (o *ordered[K, V]) top(n int, score func(*V) float64) []K {
	keys := slices.Clone(o.keys)
	slices.SortStableFunc(keys, func(a, b K) int { return cmp.Compare(score(o.m[b]), score(o.m[a])) })
	return keys[:min(n, len(keys))]
}

// rowKey is one row of the ledger.
type rowKey struct{ day, model, app string }

// counts is a ledger row's uncached input, output, cache write and cache read tokens, and its replies.
type counts [5]int64

func (c *counts) tokens() int64 { return c[0] + c[1] + c[2] + c[3] }

type replyKey struct{ id, request string }

// reply collects every transcript line of one reply, for its speed.
type reply struct {
	model, parent               string
	ts                          []float64 // when each line was written, Unix seconds
	out, think, thinkMs, toolMs int64
}

type speedSamples struct{ e2e, gen, ttft, think, tool []float64 }

type session struct {
	replies      int64
	project, day string
}

// scan is everything counted from the transcripts: ledger rows for the last env.days days, and the widget's details
// for the last 30.
type scan struct {
	root, homePrefix, today string
	since, start30          time.Time
	prices                  prices

	rows    ordered[rowKey, counts]
	seen    map[replyKey]bool
	toolIDs map[string]bool

	hours             [24][2]int64              // replies, output tokens by local hour
	weekdays          [7]int64                  // replies by weekday, Monday first
	projects          ordered[string, [2]int64] // tokens, replies
	apps              map[string]int64          // uncached input + output by app
	cost, costNoCache float64                   // API-price estimate, and the same if every cached token were plain input
	costDay           map[string]float64
	costModel         ordered[string, float64]
	unpriced          map[string]bool
	longestTokens     int64
	longestDay        string
	tools             ordered[string, int64] // tool calls by friendly name
	sessions          map[string]*session
	subReplies        int64
	thinking          int64
	todaySpan         [2]string // first and last reply today, HH:MM
	// "Insights": what happens behind each reply, also counted from your prompts and other non-reply lines.
	ins                    map[string]int64
	thinkMs, compactTokens []int64
	subModels              ordered[string, int64]
	versions               ordered[string, struct{}]
	branches               map[string]bool
	speed                  ordered[string, speedSamples]
}

func newScan(e env, p prices) *scan {
	day := func(n int) time.Time { // local midnight, n days ago
		y, m, d := e.now.Date()
		return time.Date(y, m, d-n, 0, 0, 0, 0, time.Local)
	}
	return &scan{root: filepath.Join(e.home, ".claude/projects"), homePrefix: strings.ReplaceAll(e.home, "/", "-"),
		today: e.now.Format(dateLayout), since: day(e.days), start30: day(29), prices: p,
		seen: map[replyKey]bool{}, toolIDs: map[string]bool{}, apps: map[string]int64{}, costDay: map[string]float64{},
		unpriced: map[string]bool{}, sessions: map[string]*session{}, ins: map[string]int64{}, branches: map[string]bool{}}
}

// transcripts lists root/**/*.jsonl: each directory's files, then its subdirectories, depth first, in name order, so
// rankings break ties the same way on every run. Names starting with a dot are skipped.
func transcripts(root string) []string {
	var out []string
	var walk func(dir string)
	walk = func(dir string) {
		es := entries(dir)
		for _, e := range es {
			if strings.HasSuffix(e.Name(), ".jsonl") && e.Type().IsRegular() {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
		for _, e := range es {
			if isDir(dir, e) {
				walk(filepath.Join(dir, e.Name()))
			}
		}
	}
	walk(root)
	return out
}

// entries lists dir in name order, without dot names.
func entries(dir string) []os.DirEntry {
	es, _ := os.ReadDir(dir)
	return slices.DeleteFunc(es, func(e os.DirEntry) bool { return strings.HasPrefix(e.Name(), ".") })
}

func isDir(dir string, e os.DirEntry) bool {
	if e.Type()&fs.ModeSymlink == 0 {
		return e.IsDir()
	}
	info, err := os.Stat(filepath.Join(dir, e.Name()))
	return err == nil && info.IsDir()
}

// entry is the part of a transcript line that export reads. Raw fields vary in type between lines.
type entry struct {
	Type               string          `json:"type"`
	Subtype            string          `json:"subtype"`
	Timestamp          string          `json:"timestamp"`
	ParentUUID         string          `json:"parentUuid"`
	RequestID          string          `json:"requestId"`
	SessionID          string          `json:"sessionId"`
	Entrypoint         string          `json:"entrypoint"`
	Version            string          `json:"version"`
	GitBranch          string          `json:"gitBranch"`
	IsSidechain        bool            `json:"isSidechain"`
	IsMeta             bool            `json:"isMeta"`
	IsCompactSummary   bool            `json:"isCompactSummary"`
	ThinkingDurationMs int64           `json:"thinkingDurationMs"`
	ToolInputStreamMs  int64           `json:"toolInputStreamMs"`
	PermissionDecision json.RawMessage `json:"permissionDecision"`
	ToolUseResult      json.RawMessage `json:"toolUseResult"`
	CompactMetadata    struct {
		PreTokens int64 `json:"preTokens"`
	} `json:"compactMetadata"`
	Message message `json:"message"`
}

type message struct {
	ID         string          `json:"id"`
	Model      *string         `json:"model"`
	StopReason *string         `json:"stop_reason"`
	Usage      json.RawMessage `json:"usage"`
	Content    json.RawMessage `json:"content"`
}

type usage struct {
	Input               int64 `json:"input_tokens"`
	Output              int64 `json:"output_tokens"`
	CacheWrite          int64 `json:"cache_creation_input_tokens"`
	CacheRead           int64 `json:"cache_read_input_tokens"`
	OutputTokensDetails struct {
		Thinking int64 `json:"thinking_tokens"`
	} `json:"output_tokens_details"`
	CacheCreation struct {
		Write1h int64 `json:"ephemeral_1h_input_tokens"`
		Write5m int64 `json:"ephemeral_5m_input_tokens"`
	} `json:"cache_creation"`
}

type block struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Text      string `json:"text"`
	IsError   bool   `json:"is_error"`
	ToolUseID string `json:"tool_use_id"`
	Input     struct {
		Ask string `json:"ask"`
	} `json:"input"`
}

// decode is json.Unmarshal that keeps the fields it could read when another one has an unexpected type.
func decode(b []byte, v any) bool {
	err := json.Unmarshal(b, v)
	var te *json.UnmarshalTypeError
	return err == nil || errors.As(err, &te)
}

func isNull(raw json.RawMessage) bool {
	r := bytes.TrimSpace(raw)
	return len(r) == 0 || string(r) == "null"
}

func isObject(raw json.RawMessage) bool {
	r := bytes.TrimSpace(raw)
	return len(r) > 0 && r[0] == '{'
}

// listBlocks reads content that is a list of blocks, skipping items that are not objects. ok is false for any other
// content (a string prompt, null, missing).
func listBlocks(raw json.RawMessage) (bs []block, ok bool) {
	var items []json.RawMessage
	if isNull(raw) || json.Unmarshal(raw, &items) != nil {
		return nil, false
	}
	for _, it := range items {
		var b block
		if isObject(it) && decode(it, &b) {
			bs = append(bs, b)
		}
	}
	return bs, true
}

// parseTime reads a transcript timestamp, to the microsecond.
func parseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	return t.Truncate(time.Microsecond).In(time.Local), err == nil
}

func unixSeconds(t time.Time) float64 { return float64(t.UnixMicro()) / 1e6 }

var (
	uuidRe     = regexp.MustCompile(`"uuid":"([^"]+)"`)
	tsRe       = regexp.MustCompile(`"timestamp":"([^"]+)"`)
	worktreeRe = regexp.MustCompile(`--claude-worktrees-.*|-scratchpad-.*|-wt-.*`)
)

func (s *scan) file(path string) error {
	info, err := os.Stat(path)
	if err != nil || info.ModTime().Before(s.since) {
		return nil // gone since the listing, or too old to matter
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	uuidTS := map[string]string{} // when every line was written, so a reply can find when its parent was
	var reps ordered[replyKey, reply]
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		ln, err := r.ReadBytes('\n')
		if len(ln) > 0 {
			s.line(ln, path, uuidTS, &reps)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	s.addSpeeds(&reps, uuidTS)
	return nil
}

func (s *scan) line(ln []byte, path string, uuidTS map[string]string, reps *ordered[replyKey, reply]) {
	if bytes.Contains(ln, []byte(`"uuid":"`)) {
		if mu, mt := uuidRe.FindSubmatch(ln), tsRe.FindSubmatch(ln); mu != nil && mt != nil {
			uuidTS[string(mu[1])] = string(mt[1])
		}
	}
	other := bytes.Contains(ln, []byte(`"type":"user"`)) || bytes.Contains(ln, []byte(`"type":"system"`))
	if !other && !bytes.Contains(ln, []byte(`"usage"`)) {
		return
	}
	var d entry
	if !decode(ln, &d) {
		return
	}
	if d.Type == "user" || d.Type == "system" {
		if t, ok := parseTime(d.Timestamp); ok && !t.Before(s.start30) {
			s.other(&d)
		}
		return
	}
	m := &d.Message
	if d.Type != "assistant" || isNull(m.Usage) || string(bytes.TrimSpace(m.Usage)) == "{}" || m.Model == nil || *m.Model == "<synthetic>" {
		return
	}
	t, ok := parseTime(d.Timestamp)
	if !ok || t.Before(s.since) {
		return
	}
	model := *m.Model
	var u usage
	decode(m.Usage, &u)
	recent := !t.Before(s.start30)
	key := replyKey{m.ID, d.RequestID}
	if recent {
		// One reply can be split over several lines that share its id, each with other content blocks, so tool calls
		// and thinking blocks are counted per block, and the reply's speed from all its lines, before the dedup below.
		bs, _ := listBlocks(m.Content)
		for _, b := range bs {
			switch b.Type {
			case "tool_use":
				if !s.toolIDs[b.ID] {
					s.toolIDs[b.ID] = true
					if name := cmp.Or(b.Name, "?"); !strings.HasPrefix(name, "mcp__ccd_turn") {
						parts := strings.Split(name, "__")
						*s.tools.at(parts[len(parts)-1])++
					}
				}
			case "thinking":
				s.thinking++
			}
		}
		if d.ThinkingDurationMs != 0 {
			s.thinkMs = append(s.thinkMs, d.ThinkingDurationMs)
		}
		r := reps.at(key)
		if r.ts == nil {
			r.model, r.parent = model, d.ParentUUID
		}
		r.ts = append(r.ts, unixSeconds(t))
		r.out = max(r.out, u.Output)
		r.think = max(r.think, u.OutputTokensDetails.Thinking)
		r.thinkMs += d.ThinkingDurationMs
		r.toolMs += d.ToolInputStreamMs
	}
	if s.seen[key] {
		return
	}
	s.seen[key] = true
	app := "CLI"
	if d.Entrypoint == "claude-desktop" {
		app = "Desktop"
	}
	day := t.Format(dateLayout)
	v := [4]int64{u.Input, u.Output, u.CacheWrite, u.CacheRead}
	row := s.rows.at(rowKey{day, model, app})
	for i, n := range v {
		row[i] += n
	}
	row[4]++
	if !recent {
		return
	}
	s.hours[t.Hour()][0]++
	s.hours[t.Hour()][1] += v[1]
	s.weekdays[(int(t.Weekday())+6)%7]++
	proj := s.project(path)
	p := s.projects.at(proj)
	p[0] += v[0] + v[1] + v[2] + v[3]
	p[1]++
	if d.IsSidechain {
		s.subReplies++
	} else {
		id := cmp.Or(d.SessionID, path)
		if s.sessions[id] == nil {
			s.sessions[id] = &session{}
		}
		ss := s.sessions[id]
		ss.replies++
		ss.project, ss.day = proj, day
	}
	stop := "None"
	if m.StopReason != nil {
		stop = *m.StopReason
	}
	s.ins["stop_"+stop]++
	s.ins["thinking_tokens"] += u.OutputTokensDetails.Thinking
	s.ins["write_1h"] += u.CacheCreation.Write1h
	s.ins["write_5m"] += u.CacheCreation.Write5m
	if day == s.today {
		hm := t.Format("15:04")
		if s.todaySpan[0] == "" || hm < s.todaySpan[0] {
			s.todaySpan[0] = hm
		}
		if hm > s.todaySpan[1] {
			s.todaySpan[1] = hm
		}
	}
	s.apps[app] += v[0] + v[1]
	if v[1] > s.longestTokens {
		s.longestTokens, s.longestDay = v[1], day
	}
	pr, ok := s.prices.base[model]
	if !ok {
		s.unpriced[model] = true
		return
	}
	// Haiku 5.5 charges more for a request whose whole prompt (input + cache) is over the threshold.
	if long, ok := s.prices.long[model]; ok && s.prices.longAt > 0 && v[0]+v[2]+v[3] > s.prices.longAt {
		pr = long
	}
	w1h := u.CacheCreation.Write1h
	w5m := max(0, v[2]-w1h)
	c := (float64(v[0])*pr[0] + float64(v[1])*pr[4] + float64(w5m)*pr[1] + float64(w1h)*pr[2] + float64(v[3])*pr[3]) / 1e6
	s.cost += c
	s.costDay[day] += c
	*s.costModel.at(model) += c
	s.costNoCache += (float64(v[0]+v[2]+v[3])*pr[0] + float64(v[1])*pr[4]) / 1e6
}

// project names the transcript's project folder, without the home prefix, with worktrees folded into their repo.
func (s *scan) project(path string) string {
	rel, _ := filepath.Rel(s.root, path)
	p, _, _ := strings.Cut(rel, string(filepath.Separator))
	if strings.HasPrefix(p, s.homePrefix) {
		p = strings.TrimLeft(p[len(s.homePrefix):], "-")
	}
	return cmp.Or(worktreeRe.ReplaceAllString(p, ""), "~")
}

// other counts a non-reply line of the last 30 days: your prompts, tool results, interruptions, compactions.
func (s *scan) other(d *entry) {
	if d.Version != "" {
		s.versions.at(d.Version)
	}
	if d.GitBranch != "" && d.GitBranch != "HEAD" {
		s.branches[d.GitBranch] = true
	}
	if isObject(d.PermissionDecision) {
		var pd struct {
			Source   string  `json:"source"`
			Decision *string `json:"decision"`
		}
		decode(d.PermissionDecision, &pd)
		kind := "?"
		if strings.HasPrefix(pd.Source, "user") {
			kind = "user"
		} else if pd.Decision != nil {
			kind = *pd.Decision
		}
		s.ins["perm_"+kind]++
	}
	if d.Type == "system" {
		switch d.Subtype {
		case "compact_boundary":
			s.ins["compactions"]++
			s.compactTokens = append(s.compactTokens, d.CompactMetadata.PreTokens)
		case "api_error":
			s.ins["api_errors"]++
		}
		return
	}
	if isObject(d.ToolUseResult) {
		var tur struct {
			ResolvedModel   string  `json:"resolvedModel"`
			TimedOutAfterMs float64 `json:"timedOutAfterMs"`
		}
		decode(d.ToolUseResult, &tur)
		if tur.ResolvedModel != "" {
			*s.subModels.at(tur.ResolvedModel)++
		}
		if tur.TimedOutAfterMs != 0 {
			s.ins["timeouts"]++
		}
	}
	c := d.Message.Content
	bs, _ := listBlocks(c)
	var prompt string
	if !isNull(c) && json.Unmarshal(c, &prompt) == nil {
		bs = []block{{Type: "text", Text: prompt}}
	}
	var results, errs int64
	var texts []string
	for _, b := range bs {
		switch b.Type {
		case "tool_result":
			results++
			if b.IsError {
				errs++
			}
		case "text":
			texts = append(texts, b.Text)
		}
	}
	s.ins["tool_results"] += results
	s.ins["tool_errors"] += errs
	text := strings.Join(texts, " ")
	if strings.Contains(text, "[Request interrupted") {
		s.ins["interrupts"]++
	} else if results == 0 && strings.TrimSpace(text) != "" && !strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "<") &&
		!d.IsMeta && !d.IsSidechain && !d.IsCompactSummary {
		s.ins["prompts"]++
	}
}

// addSpeeds measures one file's replies. A reply's clock starts at the line it answers (its parent: your prompt or a
// tool result) and stops at its last line. Time to first token = until its first line, minus the thinking time Claude
// Code records; "generation" = output tokens / the rest. Thinking and tool-input speeds use the durations it logs.
func (s *scan) addSpeeds(reps *ordered[replyKey, reply], uuidTS map[string]string) {
	for _, k := range reps.keys {
		r := reps.m[k]
		t0t, ok := parseTime(uuidTS[r.parent])
		if !ok {
			continue
		}
		t0, first, last := unixSeconds(t0t), slices.Min(r.ts), slices.Max(r.ts)
		dur := last - t0
		if r.out < 200 || dur < 1 || dur > 600 {
			continue
		}
		sp := s.speed.at(r.model)
		sp.e2e = append(sp.e2e, float64(r.out)/dur)
		ttft := (first - t0) - float64(r.thinkMs)/1000
		if 0 < ttft && ttft < 60 {
			sp.ttft = append(sp.ttft, ttft)
			if dur-ttft > 0.5 {
				sp.gen = append(sp.gen, float64(r.out)/(dur-ttft))
			}
		}
		if r.thinkMs > 500 && r.think > 50 {
			sp.think = append(sp.think, float64(r.think)/(float64(r.thinkMs)/1000))
		}
		if r.toolMs > 500 && r.out-r.think > 100 {
			sp.tool = append(sp.tool, float64(r.out-r.think)/(float64(r.toolMs)/1000))
		}
	}
}

var ledgerHeader = []string{"date", "model", "app", "input", "output", "cache_write", "cache_read", "replies"}

// mergeLedger folds in the existing usage-daily.csv. Claude Code deletes transcripts after cleanupPeriodDays (30 by
// default), so the CSV doubles as a ledger: a row keeps its larger count instead of shrinking when its transcripts
// are cleaned up.
func mergeLedger(path string, rows *ordered[rowKey, counts]) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil || len(recs) == 0 {
		return err
	}
	col := map[string]int{}
	for i, name := range recs[0] {
		col[name] = i
	}
	for _, name := range ledgerHeader {
		if _, ok := col[name]; !ok {
			return fmt.Errorf("%s: no %s column", path, name)
		}
	}
	for _, rec := range recs[1:] {
		key := rowKey{rec[col["date"]], rec[col["model"]], rec[col["app"]]}
		var old counts
		for i, name := range ledgerHeader[3:] {
			if old[i], err = strconv.ParseInt(rec[col[name]], 10, 64); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		if cur, ok := rows.m[key]; !ok || old.tokens() > cur.tokens() {
			*rows.at(key) = old
		}
	}
	return nil
}

func writeLedger(path string, rows *ordered[rowKey, counts]) error {
	keys := slices.Clone(rows.keys)
	slices.SortFunc(keys, func(a, b rowKey) int {
		return cmp.Or(cmp.Compare(a.day, b.day), cmp.Compare(a.model, b.model), cmp.Compare(a.app, b.app))
	})
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	w.Write(ledgerHeader)
	for _, k := range keys {
		rec := []string{k.day, k.model, k.app}
		for _, n := range rows.m[k] {
			rec = append(rec, strconv.FormatInt(n, 10))
		}
		w.Write(rec)
	}
	w.Flush()
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// copyScripts puts the widget script into the Scriptable folder if it is missing there (Scriptable was set up after
// install.sh ran; install.sh keeps a copy next to this program), and writes one copy per page, named
// "Claude Token 用量・<頁名>.js": in the widget's Script picker the user chooses the page instead of typing a Parameter.
// The copies follow the main script in iCloud, also after an in-app update, and are rewritten only when they differ.
func copyScripts(e env) error {
	src, dst := filepath.Join(e.state, widgetScript), filepath.Join(e.widget, widgetScript)
	if _, err := os.Stat(src); err == nil {
		if _, err := os.Stat(dst); errors.Is(err, fs.ErrNotExist) {
			b, err := os.ReadFile(src)
			if err == nil {
				err = os.WriteFile(dst, b, 0o644)
			}
			if err != nil {
				return err
			}
		}
	}
	if !e.pageScripts {
		return nil
	}
	var main []byte
	for _, p := range []string{dst, src} {
		if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte("Script.setWidget")) && bytes.Contains(b, []byte("pageFromName")) {
			main = b
			break
		}
	}
	if main == nil {
		return nil
	}
	for _, page := range pages {
		c := filepath.Join(e.widget, "Claude Token 用量・"+page+".js")
		if slices.Contains(e.skipPages, page) {
			if err := os.Remove(c); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			continue
		}
		if old, err := os.ReadFile(c); err == nil && bytes.Equal(old, main) {
			continue
		}
		if err := os.WriteFile(c, main, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func readHeartbeat(dir string) map[string]json.RawMessage {
	b, err := os.ReadFile(filepath.Join(dir, "heartbeat.json"))
	if err != nil {
		return nil
	}
	var hb map[string]json.RawMessage
	if json.Unmarshal(b, &hb) != nil || hb == nil {
		return nil
	}
	var events []json.RawMessage
	json.Unmarshal(hb["events"], &events)
	hb["events"], _ = json.Marshal(append([]json.RawMessage{}, events[max(0, len(events)-5):]...))
	return hb
}

// prefix is the first n characters of s.
func prefix(s string, n int) string {
	r := []rune(s)
	return string(r[:min(n, len(r))])
}
