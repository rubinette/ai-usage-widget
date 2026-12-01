package main

// AI CLI usage exporter: scans local Claude Code CLI transcripts (~/.claude/projects/**/*.jsonl)
// and Antigravity CLI transcripts, reads plan limits and Codex daily usage, and writes ai-usage.json.
//
// usage-daily.csv has one row per local day, model and app with input
// (uncached), output, cache_write, cache_read and the number of replies. Each reply is counted once (the same message
// id and request id can appear on several lines).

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
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	widgetTitle  = "AI Token 用量"
	widgetScript = widgetTitle + ".js"
)

// The pages that get a script of their own; the main script is every provider's limits (各家). Each page that shows
// Claude Code data says "Claude", so the widget's Script picker tells it apart from the Codex and Antigravity pages.
var pages = []string{"Claude", "Claude 額度", "Claude 費用", "Codex", "Codex 額度", "Antigravity", "Antigravity 額度", "Antigravity 費用"}

// Page names that earlier versions wrote a script for; their copies are deleted.
var retiredPages = []string{"趣味", "更多", "額度", "各家", "日曆", "洞察", "速度", "費用",
	"Claude 趣味", "Claude 花絮", "Claude 日曆", "Claude 洞察", "Claude 速度"}

const (
	exportLogMaxBytes  = 256 * 1024
	exportLogKeepBytes = 128 * 1024
)

func trimLogFile(path string, maxBytes, keepBytes int64) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() <= maxBytes {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil || int64(len(b)) <= keepBytes {
		return
	}
	tail := b[len(b)-int(keepBytes):]
	if idx := bytes.IndexByte(tail, '\n'); idx >= 0 && idx+1 < len(tail) {
		tail = tail[idx+1:]
	}
	// Truncate the open log inode in place so launchd keeps writing to the same descriptor.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(tail)
	_ = f.Close()
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func acquireExportLock(stateDir string) (release func(), locked bool, err error) {
	f, err := os.OpenFile(filepath.Join(stateDir, "export.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, true, nil
}

func export(e env) error {
	if e.state != "" {
		release, locked, err := acquireExportLock(e.state)
		if err != nil {
			return err
		}
		if !locked {
			fmt.Fprintln(os.Stderr, "export: another export is already running, skipping")
			return nil
		}
		defer release()
		trimLogFile(filepath.Join(e.state, "export.log"), exportLogMaxBytes, exportLogKeepBytes)
	}
	p := loadPrices(e)
	sc := loadScanCache(e.state)
	s := newScan(e, p)
	for _, path := range transcripts(s.root) {
		if err := s.file(path, sc); err != nil {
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
	agyUsage, err := exportAntigravityWithCache(e, p, sc)
	if err != nil {
		return err
	}
	sc.save()
	if info, err := os.Stat(e.widget); err == nil && info.IsDir() {
		if err := inTime(func() error { return copyScripts(e) }); err != nil {
			return err
		}
		sum := summarize(e, s, p.meta)
		var (
			wg     sync.WaitGroup
			limits []limit
			others []otherPlan
			codex  *codexUsage
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			limits = planLimits(e)
		}()
		go func() {
			defer wg.Done()
			others, codex = otherPlans(e)
		}()
		wg.Wait()
		limits, others, codex = applyLastGood(e, limits, others, codex)
		sum.Limits = limits
		sum.Others = others
		sum.Codex = codex
		sum.Antigravity = agyUsage
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(sum); err != nil {
			return err
		}
		// Written in place, never renamed onto: see inTime.
		if err := inTime(func() error {
			return os.WriteFile(filepath.Join(e.widget, "ai-usage.json"), b.Bytes(), 0o644)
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
			"詢問是否允許 ai-usage-widget 取用 iCloud 雲碟的檔案，請按「允許」；之後下一次匯出（5 分鐘內）就會成功。")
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

type claudeRowCost struct {
	tokens            int64
	cost, costNoCache float64
}

// scan is everything counted from the transcripts: ledger rows for the last env.days days, and the widget's details
// for the last 30.
type scan struct {
	root           string
	since, start30 time.Time
	prices         prices

	rows             ordered[rowKey, counts]
	seen             map[replyKey]bool
	rowCosts         map[rowKey]*claudeRowCost // per-reply cost within last 30d; falls back to ledger if transcripts are gone
	write1h, write5m int64
}

func newScan(e env, p prices) *scan {
	day := func(n int) time.Time { // local midnight, n days ago
		y, m, d := e.now.Date()
		return time.Date(y, m, d-n, 0, 0, 0, 0, time.Local)
	}
	return &scan{root: filepath.Join(e.home, ".claude/projects"), since: day(e.days), start30: day(29), prices: p,
		seen: map[replyKey]bool{}, rowCosts: map[rowKey]*claudeRowCost{}}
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
	Type      string  `json:"type"`
	Timestamp string  `json:"timestamp"`
	RequestID string  `json:"requestId"`
	Message   message `json:"message"`
}

type message struct {
	ID    string          `json:"id"`
	Model *string         `json:"model"`
	Usage json.RawMessage `json:"usage"`
}

type usage struct {
	Input         int64 `json:"input_tokens"`
	Output        int64 `json:"output_tokens"`
	CacheWrite    int64 `json:"cache_creation_input_tokens"`
	CacheRead     int64 `json:"cache_read_input_tokens"`
	CacheCreation struct {
		Write1h int64 `json:"ephemeral_1h_input_tokens"`
		Write5m int64 `json:"ephemeral_5m_input_tokens"`
	} `json:"cache_creation"`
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

// parseTime reads a transcript timestamp, to the microsecond.
func parseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	return t.Truncate(time.Microsecond).In(time.Local), err == nil
}

func (s *scan) file(path string, sc *scanCache) error {
	info, err := os.Stat(path)
	if err != nil || info.ModTime().Before(s.since) {
		return nil // gone since the listing, or too old to matter
	}
	size, mtime := info.Size(), info.ModTime().UnixNano()
	if replies, ok := sc.getClaude(path, size, mtime); ok {
		for _, r := range replies {
			s.applyReply(r)
		}
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var fileReplies []cachedClaudeReply
	fileSeen := map[replyKey]bool{}
	for {
		ln, err := r.ReadBytes('\n')
		if len(ln) > 0 {
			if cr, ok := parseClaudeLine(ln); ok {
				key := replyKey{cr.MsgID, cr.ReqID}
				if !fileSeen[key] {
					fileSeen[key] = true
					fileReplies = append(fileReplies, cr)
				}
			}
		}
		if err == io.EOF {
			sc.putClaude(path, size, mtime, fileReplies)
			for _, cr := range fileReplies {
				s.applyReply(cr)
			}
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func parseClaudeLine(ln []byte) (cachedClaudeReply, bool) {
	if !bytes.Contains(ln, []byte(`"usage"`)) {
		return cachedClaudeReply{}, false
	}
	var d entry
	if !decode(ln, &d) {
		return cachedClaudeReply{}, false
	}
	m := &d.Message
	if d.Type != "assistant" || isNull(m.Usage) || string(bytes.TrimSpace(m.Usage)) == "{}" || m.Model == nil || *m.Model == "<synthetic>" {
		return cachedClaudeReply{}, false
	}
	t, ok := parseTime(d.Timestamp)
	if !ok {
		return cachedClaudeReply{}, false
	}
	var u usage
	decode(m.Usage, &u)
	return cachedClaudeReply{
		TS:         t.UnixMicro(),
		MsgID:      m.ID,
		ReqID:      d.RequestID,
		Model:      *m.Model,
		Input:      u.Input,
		Output:     u.Output,
		CacheWrite: u.CacheWrite,
		CacheRead:  u.CacheRead,
		Write1h:    u.CacheCreation.Write1h,
		Write5m:    u.CacheCreation.Write5m,
	}, true
}

func (s *scan) applyReply(r cachedClaudeReply) {
	t := time.UnixMicro(r.TS).In(time.Local)
	if t.Before(s.since) {
		return
	}
	key := replyKey{r.MsgID, r.ReqID}
	if s.seen[key] {
		return
	}
	s.seen[key] = true
	day := t.Format(dateLayout)
	v := [4]int64{r.Input, r.Output, r.CacheWrite, r.CacheRead}
	row := s.rows.at(rowKey{day, r.Model, "CLI"})
	for i, n := range v {
		row[i] += n
	}
	row[4]++
	if !t.Before(s.start30) {
		s.write1h += r.Write1h
		s.write5m += r.Write5m
	}
	pr, ok := lookupClaudePrice(r.Model, v[0]+v[2]+v[3], s.prices)
	if !ok {
		return
	}
	w1h := r.Write1h
	w5m := max(0, v[2]-w1h)
	c := (float64(v[0])*pr[0] + float64(v[1])*pr[4] + float64(w5m)*pr[1] + float64(w1h)*pr[2] + float64(v[3])*pr[3]) / 1e6
	cn := (float64(v[0]+v[2]+v[3])*pr[0] + float64(v[1])*pr[4]) / 1e6
	k := rowKey{day, r.Model, "CLI"}
	sc := s.rowCosts[k]
	if sc == nil {
		sc = &claudeRowCost{}
		s.rowCosts[k] = sc
	}
	sc.tokens += v[0] + v[1] + v[2] + v[3]
	sc.cost += c
	sc.costNoCache += cn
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
	return writeAtomic(path, b.Bytes(), 0o644)
}

// copyScripts puts the widget script into the Scriptable folder if it is missing there (Scriptable was set up after
// install.sh ran; install.sh keeps a copy next to this program), and writes one copy per page, named
// "AI Token 用量・<頁名>.js": in the widget's Script picker the user chooses the page instead of typing a Parameter.
// The copies follow the main script in iCloud, also after an in-app update, and are rewritten only when they differ.
// Copies of skipped pages and of retired page names are deleted, so every export converges on the current set.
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
	for _, page := range slices.Concat(pages, retiredPages) {
		c := filepath.Join(e.widget, widgetTitle+"・"+page+".js")
		if slices.Contains(e.skipPages, page) || slices.Contains(retiredPages, page) {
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

// prefix is the first n characters of s.
func prefix(s string, n int) string {
	r := []rune(s)
	return string(r[:min(n, len(r))])
}
