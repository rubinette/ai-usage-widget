// Variables used by Scriptable.
// These must be at the very top of the file. Do not edit.
// icon-color: deep-brown; icon-glyph: chart-bar;
// AI 用量小工具（支援 Claude Code、Codex、Antigravity CLI）。資料來自 Mac 上 ~/.ai-usage-widget/ai-usage-widget export
// 寫到 iCloud Drive 的 ai-usage.json（Mac 每 5 分鐘更新一次）。
// 頁面：在「編輯小工具」的 Script 選「AI Token 用量」（各家）或「AI Token 用量・<頁名>」（Claude、Claude 額度、Claude 費用、Codex、Codex 額度、Antigravity、Antigravity 額度、Antigravity 費用）。

const fm = FileManager.iCloud();
const path = fm.joinPath(fm.documentsDirectory(), "ai-usage.json");

// ---------- 共用 ----------
// Large widgets use bigger type and more room; small ones have the least (both set in build()).
let BIG = false, SMALL = false;
const S = (small, big) => BIG ? big : small;
const BASE_COLORS = {
  bg: Color.dynamic(new Color("#faf9f5"), new Color("#1f1e1d")),
  card: Color.dynamic(new Color("#f0ede4"), new Color("#2b2a27")),
  text: Color.dynamic(new Color("#1f1e1d"), new Color("#f5f4ef")),
  dim: Color.dynamic(new Color("#73726c"), new Color("#a3a29c")),
  track: new Color("#9a9893", 0.25),
  actual: new Color("#d97757"),
  cache: new Color("#6a9bcc"),
  good: new Color("#5fa55a"),
  warn: new Color("#e0a050"),
  bad: new Color("#d0554a"),
};
const C = Object.assign({}, BASE_COLORS);

// ---------- 設定（存在 iCloud 的 Scriptable 資料夾，App 與小工具共用；在 App 裡執行腳本即可修改） ----------
const VERSION = "2026.12.9";
const REPO = "rubinette/ai-usage-widget";  // forked from zeuikli/claude-usage-widget
const SETTINGS_PATH = fm.joinPath(fm.documentsDirectory(), "ai-usage-settings.json");
const STATE_PATH = fm.joinPath(fm.documentsDirectory(), "ai-usage-state.json");
const DEFAULTS = {
  notifyReset: true,       // 5 小時／每週額度重置時推播
  notifyHigh: true,        // 5 小時額度超過門檻時推播
  notifyWeeklyHigh: true,  // 每週額度超過門檻時推播
  highAt: 80,              // 門檻（%）
  transparent: false,      // 透明背景（iOS 27.2 以上）
  theme: "default",        // default | warm | night
  weeklyReminder: false,   // 每週額度超過門檻時建一則提醒事項
  calendarReset: false,    // 每週額度重置時間寫進行事曆
  checkUpdates: true,      // 每 12 小時查一次 GitHub 有沒有新版
  refreshButton: true,     // 點標題列就地重畫（iOS 17 以上）
  planUSD: 100,            // Claude 費用頁比較用的訂閱月費（美元）
  agyPlanUSD: 20,          // Antigravity 費用頁比較用的訂閱月費（美元）
};
async function loadJSON(p) {
  try {
    if (!fm.fileExists(p)) return { ok: true, value: {} };
    await fm.downloadFileFromiCloud(p);
    const raw = fm.readString(p);
    if (raw == null) return { ok: false, value: {} };
    return { ok: true, value: JSON.parse(raw) || {} };
  } catch (e) {
    console.log("讀取失敗：" + e);
    return { ok: false, value: {} };
  }
}
function writeJSON(p, v) { try { fm.writeString(p, JSON.stringify(v)); } catch (e) { console.log("寫入失敗：" + e); } }
function writeMemo() { if (memoLoad.ok) writeJSON(STATE_PATH, MEMO); }
const SETTINGS = Object.assign({}, DEFAULTS, (await loadJSON(SETTINGS_PATH)).value);
const memoLoad = await loadJSON(STATE_PATH);
const MEMO = memoLoad.value;    // what has already been notified / created, and the update check

// Themes change the palette and the widget background; the transparent style shows the wallpaper.
function applyTheme(w) {  // returns true when it set a gradient or transparent background
  Object.assign(C, BASE_COLORS);
  if (SETTINGS.theme === "night") {
    Object.assign(C, { bg: new Color("#141a33"), card: new Color("#ffffff", 0.08), text: new Color("#f3f1ea"),
                       dim: new Color("#aab0c6"), track: new Color("#ffffff", 0.18) });
  }
  if (SETTINGS.transparent) {
    w.backgroundStyle = "transparent";   // iOS / iPadOS 27.2+; ignored before
    C.card = SETTINGS.theme === "night"
      ? new Color("#000000", 0.35)
      : Color.dynamic(new Color("#ffffff", 0.45), new Color("#000000", 0.3));
    return true;
  }
  if (SETTINGS.theme === "night") {
    const g = new LinearGradient();
    g.colors = [new Color("#232c57"), new Color("#0d1124")];
    g.locations = [0, 1];
    w.backgroundGradient = g;
    return true;
  }
  if (SETTINGS.theme === "warm") {
    const g = new LinearGradient();
    g.colors = [Color.dynamic(new Color("#f7cdb4"), new Color("#4a2a1e")), Color.dynamic(new Color("#faf9f5"), new Color("#1f1e1d"))];
    g.locations = [0, 0.75];
    w.backgroundGradient = g;
    C.card = Color.dynamic(new Color("#ffffff", 0.55), new Color("#ffffff", 0.07));
    return true;
  }
  return false;
}

// Apple's SF Symbols; falls back to a text glyph if the symbol is missing.
function sym(stack, name, size, color, fallback) {
  try {
    const s = SFSymbol.named(name);
    if (s) {
      s.applyFont(Font.boldSystemFont(size));
      const i = stack.addImage(s.image);
      i.imageSize = new Size(size * 1.1, size * 1.1);
      i.tintColor = color;
      return i;
    }
  } catch (e) {}
  return label(stack, fallback || "•", size, color, "bold");
}

function fmt(n) {
  if (n >= 1e8) return (n / 1e8).toFixed(n >= 1e10 ? 0 : 1) + "億";
  if (n >= 1e4) return (n / 1e4).toFixed(n >= 1e6 ? 0 : 1) + "萬";
  return String(n);
}
function change(cur, prev) {
  if (!prev) return "";
  const p = Math.round((cur / prev - 1) * 100);
  return (p >= 0 ? "↑" : "↓") + Math.abs(p) + "%";
}
function usd(n) { return n > 0 && n < 0.5 ? "<$1" : "$" + Math.round(n).toLocaleString("en-US"); }
function md(s) { return s.slice(5).replace("-", "/").replace(/^0/, "").replace("/0", "/"); }
function fmtDate(d, format) { const df = new DateFormatter(); df.dateFormat = format; return df.string(d instanceof Date ? d : new Date(d)); }
function shortTime(iso) { return fmtDate(iso, "M/d HH:mm"); }
function hhmm(d) { return fmtDate(d, "HH:mm"); }
function localDay(ms) {
  const d = new Date(ms);
  return d.getFullYear() + "-" + String(d.getMonth() + 1).padStart(2, "0") + "-" + String(d.getDate()).padStart(2, "0");
}

// weight: "bold" | "round" (big rounded numbers) | undefined
function label(stack, text, size, color, weight) {
  const t = stack.addText(text);
  t.font = weight === "round" ? Font.boldRoundedSystemFont(size) : weight === "bold" ? Font.boldSystemFont(size) : Font.systemFont(size);
  t.textColor = color;
  t.lineLimit = 1;
  t.minimumScaleFactor = 0.6;
  return t;
}

// Widget width in pt by screen size (portrait, pt): [screen width, screen height, small, medium and large].
// From Apple's HIG widget specifications; on iPad, the canvas iPadOS lays the widget out on before scaling it.
// Not in the HIG table, so measured on a device: the 402 pt iPhone, and the iPhone Duo folded (466×678) and
// unfolded (669×951), whose medium and large widgets are 340 pt wide in both states. Its small width is the
// medium widget's 158 pt height, since a small widget is as tall as a medium one.
const WIDGET_WIDTHS = {
  phone: [[320, 568, 141, 292], [360, 780, 155, 329], [375, 667, 148, 321], [375, 812, 155, 329],
    [390, 844, 158, 338], [393, 852, 158, 338], [402, 874, 169, 360], [414, 736, 159, 348],
    [414, 896, 169, 360], [428, 926, 170, 364], [430, 932, 170, 364], [466, 678, 158, 340], [669, 951, 158, 340]],
  pad: [[744, 1133, 141, 305.5], [768, 1024, 141, 305.5], [810, 1080, 146, 320.5], [820, 1180, 155, 342],
    [834, 1112, 150, 327.5], [834, 1194, 155, 342], [954, 1373, 162, 350], [970, 1389, 162, 350],
    [1024, 1366, 170, 378.5], [1192, 1590, 188, 412]],
};
// Content width: the widget's width minus 14 pt of padding on each side. A fixed-size row wider than that
// runs past both edges of the widget and is cut off. A screen missing from the table (a newer model) takes
// the row of the widest listed screen no wider than it. That is a guess, so measure the model and add a row.
function contentWidth(family) {
  const s = Device.screenSize(), sw = Math.min(s.width, s.height), sh = Math.max(s.width, s.height);
  const rows = WIDGET_WIDTHS[Device.isPad() ? "pad" : "phone"];
  const row = rows.find(r => r[0] === sw && r[1] === sh)
    || rows.filter(r => r[0] <= sw).sort((a, b) => b[0] - a[0] || a[3] - b[3])[0] || rows[0];
  return Math.floor(family === "small" ? row[2] : row[3]) - 28;
}
// Parameter 「尺規」 measures a model missing from the table. The ruler is wider than any iPhone widget and roughly
// centred, so both edges cut it. Each number sits inward of its tick and reads the width if the ruler were centred;
// on the iPhone Duo it sat 4 pt off centre (332 left, 349 right for a 340 pt widget), so average the two sides.
// A screenshot is exact: the widget's width in pixels over the screen scale. A drawn image takes the light variant
// of a dynamic colour, so the ruler brings its own white strip and black ink to stay legible in dark mode.
function rulerPage(w, d, family) {
  w.setPadding(10, 0, 10, 0);
  const W = 720, H = 104, mid = W / 2, dc = newImage(W, H), s = Device.screenSize();
  const ink = new Color("#000000"), dim = new Color("#555555");
  dc.setFillColor(new Color("#ffffff"));
  dc.fillRect(new Rect(0, 0, W, H));
  const text = (t, y, size, color, bold) => {
    dc.setFont(bold ? Font.boldSystemFont(size) : Font.systemFont(size));
    dc.setTextColor(color);
    dc.setTextAlignedCenter();
    dc.drawTextInRect(t, new Rect(mid - 150, y, 300, size + 4));
  };
  text("螢幕 " + s.width + "×" + s.height + "・" + family, 3, 11, ink, true);
  text("程式用的寬度 " + (contentWidth(family) + 28) + " pt", 18, 10, ink);
  text("請讀左右兩邊最外面、完整的數字", 31, 9, dim);
  dc.setFillColor(ink);
  dc.setFont(Font.boldSystemFont(8));
  dc.setTextColor(ink);
  for (let k = 0; k <= mid; k++) {  // k pt from the centre: an edge here means a widget 2k pt wide
    if (k % 5 === 0) [mid - k, mid + k].forEach(x => dc.fillRect(new Rect(x - 0.5, 45, 1, k % 10 === 0 ? 12 : 6)));
    if (k % 5 || k < 50) continue;
    const y = 59 + (k / 5 % 4) * 11;  // four rows, so neighbouring numbers do not overlap
    dc.setTextAlignedLeft();
    dc.drawTextInRect(String(2 * k), new Rect(mid - k, y, 20, 10));
    dc.setTextAlignedRight();
    dc.drawTextInRect(String(2 * k), new Rect(mid + k - 20, y, 20, 10));
  }
  addImg(w, dc.getImage(), W, H);
}

function newImage(w, h) {
  const dc = new DrawContext();
  dc.size = new Size(w, h);
  dc.opaque = false;
  dc.respectScreenScale = true;
  return dc;
}
function addImg(stack, img, w, h) {
  const i = stack.addImage(img);
  i.imageSize = new Size(w, h);
  i.leftAlignImage();
  return i;
}

// Header: ✻ title ……… 3 分鐘前（orange after 90 minutes, or cached age）
function header(w, d, title, color = C.actual, opts = null) {
  const h = w.addStack();
  h.centerAlignContent();
  sym(h, "sparkle", S(12, 14), color, "✻");
  h.addSpacer(4);
  label(h, title, S(12, 14), C.text, "bold");
  h.addSpacer();
  if (d) ageLabel(h, d, S(10, 11), opts && opts.cacheMins ? opts.cacheMins : 0);
  // Tapping the title bar reloads the widget in place (a stack action, iOS 17+), so you need not open Scriptable.
  // The system refresh button (addRefreshButton) is a 40 pt circle that made iOS shrink the whole page,
  // so the bar itself is the button and a small ↻ glyph only marks it. The render ignores the action id.
  // Older Scriptable versions lack the method, so check before calling.
  if (SETTINGS.refreshButton && typeof h.setAction === "function") {
    h.addSpacer(3);
    sym(h, "arrow.clockwise", S(9, 10), C.dim, "↻");
    h.setAction("重新整理", { id: "refresh" });
  }
  return h;
}
// Live date text: iOS redraws it every second on its own, so it stays right between widget refreshes.
// style: "relative" (「3 分鐘」) or "timer" (「1:45:12」). The box has a fixed width because a live date
// text otherwise takes all the room it can get.
function liveDate(stack, date, style, size, color, width, weight) {
  const box = stack.addStack();
  box.size = new Size(width, 0);
  const t = box.addDate(date);
  if (style === "timer") t.applyTimerStyle(); else t.applyRelativeStyle();
  t.font = weight === "bold" ? Font.boldSystemFont(size) : Font.systemFont(size);
  t.textColor = color;
  t.lineLimit = 1;
  t.minimumScaleFactor = 0.7;
  t.rightAlignText();
  return t;
}
// Time left until x resets, ticking: 「1:45:12」. Only under 24 hours (a timer reads badly beyond that).
function canTick(x) {
  if (!x || !x.resets) return false;
  const ms = new Date(x.resets) - Date.now();
  return ms > 0 && ms < 86400000;
}
function formatAgeMins(mins, compact) {
  if (mins < 60) return compact ? mins + "m" : mins + " 分前";
  if (mins < 1440) return compact ? Math.floor(mins / 60) + "h" : Math.floor(mins / 60) + " 小時前";
  return Math.floor(mins / 1440) + (compact ? "d" : " 天前");
}
function limitCacheAgeMin(limits, d) {
  const genMs = d && d.generated ? new Date(d.generated).getTime() : NaN;
  if (!Number.isFinite(genMs)) return 0;
  let oldest = 0;
  for (const x of limits || []) {
    if (!x || !x.at) continue;
    const atMs = new Date(x.at).getTime();
    if (!Number.isFinite(atMs)) continue;
    const mins = Math.round((genMs - atMs) / 60000);
    if (mins > oldest) oldest = mins;
  }
  return oldest >= 10 ? oldest : 0;
}
function limitCacheMins(limits, d) {
  const gap = limitCacheAgeMin(limits, d);
  if (!gap) return 0;
  const genMs = new Date(d.generated).getTime();
  return Math.max(0, Math.round((Date.now() - genMs) / 60000)) + gap;
}
function shortWindowLabel(l) { return l === "5 小時" ? "5h" : l === "每週" ? "週" : l; }
// Plain text, worked out when the widget is drawn. (A live relative date follows the phone's region
// format and came out as 「20 min, 44 sec前」.) A small widget shows the clock time instead (「16:27」):
// 「4 分鐘前」 left no room for a long title such as 「Antigravity」 on a 130 pt wide small widget.
function ageLabel(stack, d, size, cacheMins = 0) {
  if (cacheMins > 0) {
    label(stack, SMALL ? "快取" : "快取 " + formatAgeMins(cacheMins), size, C.warn);
    return;
  }
  const gen = new Date(d.generated);
  const mins = Math.max(0, Math.round((Date.now() - gen.getTime()) / 60000));
  const color = mins > 90 ? C.warn : C.dim;
  const text = SMALL && mins < 1440 ? hhmm(gen)
    : mins < 1 ? "剛剛" : mins < 60 ? mins + " 分鐘前" : mins < 1440 ? Math.floor(mins / 60) + " 小時前" : shortTime(d.generated);
  label(stack, text, size, color);
}

function card(parent, width, pad) {
  const s = parent.addStack();
  s.layoutVertically();
  s.backgroundColor = C.card;
  s.cornerRadius = S(10, 12);
  const p = pad || S([6, 8, 6, 8], [9, 10, 9, 10]);
  s.setPadding(p[0], p[1], p[2], p[3]);
  if (width) s.size = new Size(width, 0);
  return s;
}
function tile(parent, title, value, sub, color, width, valueSize) {
  const s = card(parent, width);
  label(s, title, S(10, 11), color, "bold");
  if (BIG) s.addSpacer(2);
  label(s, value, valueSize || S(19, 22), C.text, "round");
  if (sub) label(s, sub, S(9, 10), C.dim);
  return s;
}
// A row of n equal tiles across the content width.
function tiles(w, items, width, valueSize) {
  const row = w.addStack();
  row.spacing = S(6, 8);
  const tw = Math.floor((width - S(6, 8) * (items.length - 1)) / items.length);
  items.forEach(([t, v, s, c]) => tile(row, t, v, s, c, tw, valueSize));
  return row;
}

function notice(w, d, title, color, head, body, lines = 4) {
  header(w, d, title, color);
  w.addSpacer(8);
  label(w, head, 13, C.text, "bold");
  label(w, body, 10, C.dim).lineLimit = lines;
  w.addSpacer();
}
function oldData(w, title, d, msg) {
  // Say which copy the phone has, so it is clear the phone is behind (not the Mac).
  notice(w, d, title, C.actual, msg || "這份資料還沒有這一頁",
    "手機上的資料是 " + (d ? shortTime(d.generated) : "舊的") + " 產生的，早於這一頁上線。Mac 每 5 分鐘更新；" +
    "點一下小工具會打開 Scriptable 重新讀取，回到主畫面就會出現。");
}

// ---------- 圖 ----------
function fillRoundRect(dc, x, y, w, h, r, color) {
  const p = new Path();
  p.addRoundedRect(new Rect(x, y, w, h), r, r);
  dc.addPath(p);
  dc.setFillColor(color);
  dc.fillPath();
}
function bars(values, color, w, h, highlight, ticks) {
  const dc = newImage(w, h + (ticks ? 12 : 0));
  if (!values || !values.length) return dc.getImage();
  const max = Math.max(...values, 1), gap = 2;
  const bw = (w - gap * (values.length - 1)) / values.length;
  values.forEach((v, i) => {
    const bh = Math.max(v > 0 ? 2 : 0, (v / max) * h);
    fillRoundRect(dc, i * (bw + gap), h - bh, bw, bh, 1.5, i === highlight ? C.actual : color);
  });
  if (ticks) {
    dc.setFont(Font.systemFont(9));
    dc.setTextColor(C.dim);
    ticks.forEach(([i, text]) => {
      const x = i * (bw + gap);
      if (i === values.length - 1) { dc.setTextAlignedRight(); dc.drawTextInRect(text, new Rect(Math.max(0, x + bw - 40), h + 2, 40, 11)); }
      else if (i === 0) { dc.setTextAlignedLeft(); dc.drawTextInRect(text, new Rect(0, h + 2, 40, 11)); }
      else { dc.setTextAlignedCenter(); dc.drawTextInRect(text, new Rect(x + bw / 2 - 20, h + 2, 40, 11)); }
    });
  }
  return dc.getImage();
}
function progress(width, pct, color, h, track = C.track) {
  const dc = newImage(width, h);
  fillRoundRect(dc, 0, 0, width, h, h / 2, track);
  if (pct > 0) fillRoundRect(dc, 0, 0, Math.max(h, width * Math.min(pct, 100) / 100), h, h / 2, color);
  return dc.getImage();
}
// Name ███████ value rows.
function rankBars(list, w, rowH, nameW, fmtValue, fontSize, accent = C.actual) {
  const fs = fontSize || 10;
  const dc = newImage(w, rowH * list.length);
  if (!list.length) return dc.getImage();
  const max = Math.max(...list.map(x => x[1]), 1);
  const maxLen = Math.max(...list.map(([, n]) => String(fmtValue(n)).length), 4);
  const numW = Math.max(46, Math.ceil(maxLen * fs * 0.65) + 4), barW = Math.max(12, w - nameW - numW - 6);
  list.forEach(([name, n], i) => {
    const y = i * rowH;
    dc.setFont(Font.systemFont(fs));
    dc.setTextColor(C.dim);
    dc.setTextAlignedLeft();
    const ty = y + (rowH - fs * 1.25) / 2;
    dc.drawTextInRect(name, new Rect(0, ty, nameW - 4, rowH));
    const bh = Math.min(rowH - 7, fs * 0.9);
    fillRoundRect(dc, nameW, y + (rowH - bh) / 2, Math.max(3, n / max * barW), bh, bh / 2, i === 0 ? accent : C.cache);
    dc.setTextAlignedRight();
    dc.drawTextInRect(fmtValue(n), new Rect(w - numW, ty, numW, rowH));
  });
  return dc.getImage();
}
// Ring gauge with the percentage in the middle.
function ring(size, pct, color, opts = {}) {
  const dc = newImage(size, size);
  const lw = opts.lw || Math.max(5, size * 0.11), r = (size - lw) / 2, c = size / 2;
  const arc = (to, col) => {
    const p = new Path();
    const steps = Math.max(2, Math.ceil(to * 60));
    for (let i = 0; i <= steps; i++) {
      const a = -Math.PI / 2 + 2 * Math.PI * to * i / steps;
      const pt = new Point(c + r * Math.cos(a), c + r * Math.sin(a));
      if (i === 0) p.move(pt); else p.addLine(pt);
    }
    dc.addPath(p);
    dc.setStrokeColor(col);
    dc.setLineWidth(lw);
    dc.strokePath();
  };
  arc(1, opts.track || C.track);
  if (pct > 0) arc(Math.min(pct, 100) / 100, color);
  dc.setTextAlignedCenter();
  dc.setFont(Font.boldRoundedSystemFont(size * (opts.fontScale || 0.25)));
  dc.setTextColor(color);
  dc.drawTextInRect(opts.text ?? (pct + "%"), new Rect(0, c - size * (opts.sub ? 0.2 : 0.16), size, size * 0.34));
  if (opts.sub) {
    dc.setFont(Font.systemFont(size * (opts.subScale || 0.12)));
    dc.setTextColor(opts.subColor || C.dim);
    dc.drawTextInRect(opts.sub, new Rect(0, c + size * 0.1, size, size * 0.2));
  }
  return dc.getImage();
}

// ---------- 額度 ----------
function limitColor(p) { return p >= (SETTINGS.highAt || 80) ? C.bad : p >= 50 ? C.warn : C.good; }
function limitPct(x) { return x.resets && new Date(x.resets) <= Date.now() ? 0 : x.percent; }
function formatLeftMins(mins) {
  const hrs = Math.floor(mins / 60), rem = mins % 60;
  return hrs ? (rem ? hrs + " 小時 " + rem + " 分" : hrs + " 小時") : mins + " 分";
}
function resetText(x, short) {
  if (!x.resets) return "";
  const t = new Date(x.resets), ms = t - Date.now();
  if (ms <= 0) return "已重置";
  if (ms < 60000) return short ? "不到 1 分後重置" : hhmm(t) + " 重置・不到 1 分";
  const mins = Math.round(ms / 60000), left = formatLeftMins(mins);
  if (mins < 1440) return short ? left + "後重置" : hhmm(t) + " 重置・還有 " + left;
  const wd = "日一二三四五六"[t.getDay()];
  return short ? "週" + wd + "重置" : "週" + wd + " " + shortTime(x.resets).split(" ")[1] + " 重置";
}
function windowHours(label) {
  if (label === "5 小時") return 5;
  if (label === "每週" || label.startsWith("每週 ")) return 168;
  let m = /^(\d+(?:\.\d+)?)\s*小時$/.exec(label);
  if (m) return Number(m[1]);
  m = /^(\d+(?:\.\d+)?)\s*天$/.exec(label);
  return m ? Number(m[1]) * 24 : null;
}
function limitResetShort(x) {
  if (!x.resets && !x.percent) return "未使用";
  return resetText(x, true) || (x.at ? shortTime(x.at) : "–");
}
function poolSummaryRow(w, pool, size) {
  const r = w.addStack();
  r.centerAlignContent();
  label(r, pool.models || pool.name, size, C.dim, "bold");
  (pool.limits || []).slice(0, 2).forEach((x, i) => {
    const p = limitPct(x);
    label(r, (i ? "｜" : "・") + x.label + " ", size, C.dim);
    label(r, p + "%", size, limitColor(p), "bold");
  });
  r.addSpacer();
  const active = (pool.limits || []).find(x => x.resets);
  if (active) label(r, poolReset(active), size - 1, C.dim);
  else if ((pool.limits || []).length) label(r, "未使用", size - 1, C.dim);
}
function mainLimits(d) { return (d.limits || []).filter(x => !x.label.startsWith("每週 ")); }
function limitRow(w, x, width) {
  const p = limitPct(x);
  const h = w.addStack();
  h.centerAlignContent();
  label(h, x.label, S(11, 13), C.text, "bold");
  h.addSpacer(6);
  label(h, p + "%", S(11, 13), limitColor(p), "bold");
  h.addSpacer();
  if (canTick(x)) {
    label(h, hhmm(x.resets) + " 重置・還有 ", S(9, 11), C.dim);
    liveDate(h, new Date(x.resets), "timer", S(9, 11), C.dim, S(9, 11) * 3.6);
  } else label(h, resetText(x, false), S(9, 11), C.dim);
  w.addSpacer(S(3, 5));
  addImg(w, progress(width, p, limitColor(p), S(6, 8)), width, S(6, 8));
}

// ---------- 頁面 ----------
// ---- 用量：Claude, Codex and Antigravity share one layout ----
// Each page turns its part of ai-usage.json into u, and usageLayout draws every u the same way:
//   name, hex                      title and colour
//   last30, prev30                 tokens, cache included
//   actual30, cacheShare           tokens without cache and the cache's % of last30, or null with no split (Codex)
//   latest                         the newest day's tile: { label, total, sub }
//   bars, heat                     [date, tokens] for the last 30 days and for up to half a year, ending at the newest day
//   lifetime, lifetimeSub          cumulative tokens and coverage scope (active days + since date, or account-wide for Codex)
//   peak, streak, best             null when the source leaves them out (an older Mac, or OpenAI's statistics)
//   plan                           { name, limits: 5 小時 and 每週 } for the footer, or null
const CODEX = "#9a7fe0";        // not Claude's orange, nor the green / amber / red that mean limit levels
const ANTIGRAVITY = "#2e9e9b";  // teal, distinct from Claude's terracotta and Codex's purple
function usageTitle(name, family) { return family === "small" ? name : name + " 用量"; }
function usagePlan(name, limits) {
  const L = windows({ limits: limits || [] }).filter(Boolean);
  return L.length ? { name, limits: L } : null;
}
// Claude and Antigravity count up to today and split out the cache.
function splitTotals(L, P, T) {
  const lt = L?.total || 0, la = L?.actual || 0, lc = L?.cache || 0, pt = P?.total || 0, tt = T?.total || 0, tc = T?.cache || 0;
  return { last30: lt, prev30: pt, actual30: la, cacheShare: lt ? Math.round(lc / lt * 1000) / 10 : 0,
    latest: { label: "今天", total: tt, sub: tt ? "快取 " + fmt(tc) : "今天還沒用" } };
}
function formatSince(since, latestDate) {
  if (typeof since !== "string" || since.length < 10) return "";
  const latestYear = latestDate ? String(latestDate).slice(0, 4) : "";
  if (latestYear && since.slice(0, 4) !== latestYear) {
    return since.slice(2, 4) + "/" + Number(since.slice(5, 7)) + " 起";
  }
  return md(since) + " 起";
}
function ledgerLifetimeSub(activeDays, since, heat, latestDate) {
  let count = activeDays, start = since;
  if ((count == null || !start) && Array.isArray(heat) && heat.length) {
    const nz = heat.filter(x => x[1] > 0);
    if (nz.length && nz[0][0] > heat[0][0]) {
      count = nz.length;
      start = nz[0][0];
    } else if (nz.length) {
      return "本機帳本";
    }
  }
  if (!count) return "還沒有紀錄";
  const sinceText = formatSince(start, latestDate);
  return sinceText ? count + " 天・" + sinceText : count + " 天紀錄";
}
function usageLayout(w, d, family, u) {
  const cw = contentWidth(family), color = new Color(u.hex);
  const known = (n, f) => n == null ? "–" : f(n);
  const days = n => known(n, v => v + " 天");
  // Days run from thousands to billions of tokens; on a linear scale one big day flattens the rest, so bars use the square root.
  const heights = u.bars.map(v => Math.sqrt(v[1]));
  header(w, d, usageTitle(u.name, family), color);
  if (family === "small") {
    w.addSpacer(6);
    label(w, "近 30 天總量", 10, color, "bold");
    label(w, fmt(u.last30), 26, C.text, "round");
    label(w, (u.actual30 == null ? "" : "實際 " + fmt(u.actual30) + "・") + u.latest.label + " " + fmt(u.latest.total), 9, C.dim);
    w.addSpacer();
    addImg(w, bars(heights, color, cw, 22), cw, 22);
    w.addSpacer(6);
    label(w, "累計 " + known(u.lifetime, fmt) + "・連用 " + days(u.streak), 9, C.dim);
    return;
  }
  const vs = change(u.last30, u.prev30);
  w.addSpacer(S(6, 8));
  tiles(w, [
    ["近 30 天總量", fmt(u.last30), vs ? "比前 30 天 " + vs : "前 30 天沒用", color],
    [u.latest.label, fmt(u.latest.total), u.latest.sub, color],
    ["累計", known(u.lifetime, fmt), u.lifetimeSub || "–", color],
  ], cw);
  const n = u.bars.length - 1;
  const chartTicks = u.bars.length ? [...new Set([0, n >> 1, n])].map(i => [i, md(u.bars[i][0])]) : undefined;
  const chart = h => addImg(w, bars(heights, color, cw, h, undefined, chartTicks), cw, h + 12);
  const footer = size => {
    const r = w.addStack();
    r.centerAlignContent();
    if (!u.plan) return label(r, "單日最高 " + known(u.peak, fmt) + "・連用 " + days(u.streak) + "・最長 " + days(u.best), size, C.dim);
    label(r, "單日最高 " + known(u.peak, fmt), size, C.dim);
    u.plan.limits.forEach((x, i) => {
      label(r, (i ? "｜" : "・" + u.plan.name + " ") + x.label + " ", size, C.dim);
      label(r, limitPct(x) + "%", size, limitColor(limitPct(x)), "bold");
    });
  };
  if (family === "medium") {
    w.addSpacer(6);
    chart(26);
    w.addSpacer(3);
    footer(10);
    w.addSpacer();
    return;
  }
  w.addSpacer(8);
  const sec = w.addStack();
  sec.centerAlignContent();
  label(sec, "每日總用量", 12, C.dim, "bold");
  sec.addSpacer();
  label(sec, u.actual30 != null ? "實際 " + fmt(u.actual30) + "・快取 " + u.cacheShare + "%"
    : vs ? "前 30 天 " + vs : "最長 " + days(u.best), 10, C.dim);
  w.addSpacer(4);
  chart(40);
  w.addSpacer();
  const calHead = w.addStack();
  calHead.centerAlignContent();
  label(calHead, "半年紀錄", 11, C.dim, "bold");
  if (u.streak != null || u.best != null) {
    calHead.addSpacer();
    const streakParts = [];
    if (u.streak != null) streakParts.push("連用 " + days(u.streak));
    if (u.best != null) streakParts.push("最長 " + days(u.best));
    label(calHead, streakParts.join("・"), 10, C.dim);
  }
  w.addSpacer(3);
  const img = calendarGrid(u.heat, 26, cw, 2, true, u.hex);
  addImg(w, img, cw, img.size.height);
  w.addSpacer();
  footer(11);
}
function usagePage(w, d, family) {
  usageLayout(w, d, family, {
    name: "Claude", hex: "#d97757", ...splitTotals(d.last30, d.prev30, d.today),
    bars: d.daily.map(x => [x.date, x.actual + x.cache]), heat: d.calendar,
    lifetime: d.lifetime,
    lifetimeSub: d.lifetime == null ? "–" : ledgerLifetimeSub(d.active_days, d.since, d.calendar, d.range?.[1]),
    peak: d.peak, streak: d.streak, best: d.best_streak, plan: usagePlan("Claude", d.limits),
  });
}
// Codex：OpenAI's daily statistics for the whole account. They lag a day or two and split days by UTC,
// so the newest day is rarely today and there is no cache split.
function codexPage(w, d, family) {
  const x = d.codex, title = usageTitle("Codex", family);
  if (x === undefined) return oldData(w, title, d);
  if (!x || !x.daily.length) return notice(w, d, title, new Color(CODEX), ...(x
    ? ["還沒有 Codex 用量", "Codex 還沒有每天的統計，用過一兩天後就會出現。"]
    : ["讀不到 Codex 用量", "這台 Mac 沒找到 Codex，或讀不到它的用量。裝好 Codex CLI 並登入後，下一次匯出就會出現。"]));
  const last = x.daily.slice(-30), sum = a => a.reduce((s, v) => s + v[1], 0), [date, total] = last[last.length - 1];
  // ChatGPT's limits are the ones Codex spends.
  const gpt = (d.others || []).find(o => o.name === "ChatGPT");
  usageLayout(w, d, family, {
    name: "Codex", hex: CODEX, last30: sum(last), prev30: sum(x.daily.slice(-60, -30)), actual30: null, cacheShare: null,
    latest: { label: date === d.range[1] ? "今天" : "最新一天", total, sub: md(date) }, bars: last, heat: x.daily,
    lifetime: x.lifetime, lifetimeSub: x.lifetime != null ? "全帳號統計" : "–",
    peak: x.peak, streak: x.streak, best: x.best_streak, plan: gpt ? usagePlan("ChatGPT", gpt.limits) : null,
  });
}
// Antigravity：local transcripts plus the Mac's ledger, by local day.
function antigravityPage(w, d, family) {
  const x = d.antigravity, title = usageTitle("Antigravity", family);
  if (x === undefined) return oldData(w, title, d);
  if (!x || !x.daily.length) return notice(w, d, title, new Color(ANTIGRAVITY), ...(x
    ? ["還沒有 Antigravity 用量", "這台 Mac 還沒有可統計的本機對話紀錄，用 Antigravity 對話後就會出現。"]
    : ["沒找到 Antigravity", "這台 Mac 沒找到 agy CLI。安裝並使用後，下一次匯出就會出現。"]));
  // The footer shows the fullest of Antigravity's quota pools (Gemini, Claude/GPT); a tie keeps the first.
  const pool = busiestPool((d.others || []).filter(o => o.name === "Antigravity" && (o.limits || []).length));
  usageLayout(w, d, family, {
    name: "Antigravity", hex: ANTIGRAVITY, ...splitTotals(x.last30, x.prev30, x.today), bars: x.daily.slice(-30), heat: x.daily,
    lifetime: x.lifetime,
    lifetimeSub: x.lifetime == null ? "–" : ledgerLifetimeSub(x.active_days, x.since, x.daily, d.range?.[1]),
    peak: x.peak, streak: x.streak, best: x.best_streak,
    plan: pool ? usagePlan(pool.models || "Antigravity", pool.limits) : null,
  });
}

// At the current pace, how full the window will be when it resets (null when too early to tell).
function pace(x, windowHours) {
  if (!windowHours || !x.resets) return null;
  const now = Date.now(), resetMs = new Date(x.resets).getTime();
  if (resetMs <= now) return null;
  const atMs = x.at ? new Date(x.at).getTime() : NaN;
  const ref = Number.isFinite(atMs) && atMs <= now ? atMs : now;
  const left = (resetMs - ref) / 3600000, used = windowHours - left;
  const minUsed = Math.max(0.25, windowHours * 0.02);
  if (left <= 0 || used < minUsed) return null;
  return Math.min(999, Math.round(limitPct(x) / used * windowHours));
}
function depleteText(x, wh) {
  if (!wh || !x || !x.resets) return null;
  const now = Date.now(), resetMs = new Date(x.resets).getTime();
  if (!Number.isFinite(resetMs) || resetMs <= now) return null;
  const pct = limitPct(x);
  if (pct >= 100) return "已達上限";
  if (pct <= 0) return null;
  const atMs = x.at ? new Date(x.at).getTime() : NaN;
  const ref = Number.isFinite(atMs) && atMs <= now ? atMs : now;
  const left = (resetMs - ref) / 3600000, used = wh - left;
  const minUsed = Math.max(0.25, wh * 0.02);
  if (left <= 0 || used < minUsed) return null;
  if (pct / used * wh < 100) return null;
  const depleteAtMs = ref + (used * (100 - pct) / pct) * 3600000;
  if (depleteAtMs >= resetMs) return null;
  const mins = Math.round((depleteAtMs - now) / 60000);
  if (mins < 1) return "即將用完";
  if (mins < 60) return "約 " + mins + " 分用完";
  if (mins < 1440) return "約 " + formatLeftMins(mins) + "用完";
  let days = Math.floor(mins / 1440), hrs = Math.round((mins % 1440) / 60);
  if (hrs === 24) { days++; hrs = 0; }
  return "約 " + days + " 天" + (hrs ? " " + hrs + " 小時" : "") + "用完";
}
function hottestPace(limits) {
  let best = null;
  for (const x of limits || []) {
    const wh = windowHours(x.label), p = pace(x, wh);
    if (p !== null && p >= 100 && (!best || p > best.pace)) {
      best = { x, pace: p, deplete: depleteText(x, wh) };
    }
  }
  return best;
}

function limitsLayout(w, d, family, u) {
  const cw = contentWidth(family), main = u.main || [], extra = u.extra || [], otherPools = u.otherPools || [];
  const cacheMins = limitCacheMins(main.concat(extra, ...otherPools.map(p => p.limits || [])), d);
  if (family === "small") {
    header(w, d, u.smallTitle, u.color, { cacheMins });
    let rs;
    if (u.poolName) {
      w.addSpacer(2);
      label(w, u.poolName, 9, u.color, "bold");
      w.addSpacer(2);
      rs = Math.min(56, Math.floor((cw - 6) / 2) - 6);
    } else {
      w.addSpacer(6);
      rs = Math.min(64, Math.floor((cw - 6) / 2));
    }
    const r = w.addStack();
    main.slice(0, 2).forEach((x, i) => {
      if (i) r.addSpacer();
      const s = r.addStack();
      s.layoutVertically();
      s.centerAlignContent();
      addImg(s, ring(rs, limitPct(x), limitColor(limitPct(x))), rs, rs);
      s.addSpacer(u.poolName ? 2 : 3);
      label(s, x.label, u.poolName ? 9 : 10, C.text, "bold");
    });
    w.addSpacer();
    if (otherPools.length) {
      const lead = main.find(x => x.resets) || main[0];
      if (lead) label(w, lead.label + "：" + limitResetShort(lead), 9, C.dim);
      const parts = (otherPools[0].limits || []).slice(0, 2).map(x => shortWindowLabel(x.label) + " " + limitPct(x) + "%");
      const more = otherPools.length > 1 ? " +" + (otherPools.length - 1) : "";
      if (parts.length) label(w, (otherPools[0].models || otherPools[0].name) + "：" + parts.join("・") + more, 9, C.dim);
    } else {
      if (main[0]) label(w, main[0].label + "：" + limitResetShort(main[0]), 9, C.dim);
      if (main[1]) label(w, main[1].label + "：" + limitResetShort(main[1]), 9, C.dim);
    }
    return;
  }
  header(w, d, u.title, u.color, { cacheMins });
  const half = Math.floor((cw - 8) / 2);
  let size;
  if (BIG) {
    if (u.poolName) {
      w.addSpacer(6);
      label(w, u.poolName, 12, u.color, "bold");
      w.addSpacer(4);
    } else w.addSpacer(10);
    size = Math.min(otherPools.length ? 70 : 76, half - 58);
  } else {
    w.addSpacer(6);
    size = Math.min(62, half - 70);
  }
  const r = w.addStack();
  r.spacing = 8;
  main.slice(0, 2).forEach(x => {
    const c = r.addStack();
    c.size = new Size(half, 0);
    c.centerAlignContent();
    const p = limitPct(x);
    addImg(c, ring(size, p, limitColor(p)), size, size);
    c.addSpacer(8);
    const t = c.addStack();
    t.layoutVertically();
    label(t, x.label, S(12, 15), C.text, "bold");
    t.addSpacer(S(2, 4));
    if (canTick(x)) {
      const lr = t.addStack();
      lr.centerAlignContent();
      if (!BIG) label(lr, "還有 ", S(10, 12), limitColor(p), "bold");
      liveDate(lr, new Date(x.resets), "timer", S(10, 13), limitColor(p), S(10, 13) * 3.8, "bold");
    } else if (!x.resets && !x.percent) {
      label(t, "未使用", S(10, 12), C.dim);
    } else {
      const rs = resetText(x, true);
      // Large: just the time left (「1 小時 49 分」) so it fits beside the ring; medium keeps 「還有 …」.
      const left = rs.endsWith("後重置") ? rs.replace("後重置", "") : rs;
      if (left) label(t, BIG || !rs.endsWith("後重置") ? left : "還有 " + left, S(10, 12), limitColor(p), "bold");
    }
    if (x.resets && new Date(x.resets) > Date.now()) {
      label(t, fmtDate(x.resets, new Date(x.resets) - Date.now() < 86400000 ? "HH:mm" : "M/d HH:mm") + " 重置", S(9, 11), C.dim);
    } else if (!x.resets && x.percent && x.at) label(t, shortTime(x.at), S(9, 11), C.dim);
  });
  if (family === "medium") {
    w.addSpacer(6);
    if (otherPools.length) poolSummaryRow(w, otherPools[0], 10);
    w.addSpacer();
    return;
  }
  w.addSpacer(otherPools.length ? 12 : 18);
  const paces = main.slice(0, 2).map(x => [x, pace(x, windowHours(x.label))]).filter(([, p]) => p !== null);
  if (paces.length) {
    tiles(w, paces.map(([x, p]) => {
      const dep = p >= 100 ? depleteText(x, windowHours(x.label)) : null;
      return [x.label + "照這速度", "約 " + p + "%", dep || (p >= 100 ? "會在重置前用完" : "重置時會用到"), limitColor(p)];
    }), cw, 20);
    w.addSpacer(otherPools.length ? 12 : 16);
  }
  extra.forEach((x, i) => { if (i) w.addSpacer(6); limitRow(w, x, cw); });
  if (otherPools.length) {
    if (extra.length) w.addSpacer(8);
    if (otherPools.length === 1 && !extra.length) {
      const op = otherPools[0];
      label(w, op.models || op.name, 12, C.text, "bold");
      (op.limits || []).slice(0, 2).forEach(x => { w.addSpacer(4); poolRow(w, x, cw); });
    } else {
      otherPools.slice(0, 3).forEach((op, i) => { if (i) w.addSpacer(5); poolSummaryRow(w, op, 11); });
    }
  }
  w.addSpacer();
}

function limitsPage(w, d, family) {
  if (!("limits" in d)) return oldData(w, "Claude 額度", d);
  const list = d.limits || [];
  if (!list.length) return notice(w, d, "Claude 額度", C.actual, "這次沒讀到 Claude 額度",
    "這台 Mac 沒讀到 Claude 額度。請確認已安裝並在終端機執行 claude 登入一次。");
  limitsLayout(w, d, family, {
    smallTitle: "Claude 額度", title: "Claude 方案額度", color: C.actual,
    main: mainLimits(d), extra: list.filter(x => x.label.startsWith("每週 ")),
  });
}

function codexLimitsPage(w, d, family) {
  if (!Array.isArray(d.others)) return oldData(w, "Codex 額度", d);
  const gpt = d.others.find(o => o.name === "ChatGPT"), color = new Color(CODEX);
  if (!gpt) return notice(w, d, "Codex 額度", color, "沒找到 Codex", "這台 Mac 沒找到 Codex CLI。裝好並登入後，下一次匯出就會出現。");
  const list = gpt.limits || [];
  if (!list.length) return notice(w, d, "Codex 額度", color, "這次沒讀到 Codex 額度", "這台 Mac 找到了 Codex，但查詢失敗。通常是沒登入：請在終端機執行 codex 登入一次。");
  const plan = gpt.plan ? gpt.plan.charAt(0).toUpperCase() + gpt.plan.slice(1) : "";
  limitsLayout(w, d, family, {
    smallTitle: "Codex 額度", title: plan ? "Codex 方案額度・" + plan : "Codex 方案額度", color,
    main: list.slice(0, 2), extra: list.slice(2),
  });
}

function antigravityLimitsPage(w, d, family) {
  if (!Array.isArray(d.others)) return oldData(w, "Antigravity 額度", d);
  const all = d.others.filter(o => o.name === "Antigravity"), color = new Color(ANTIGRAVITY);
  if (!all.length) return notice(w, d, "Antigravity 額度", color, "沒找到 Antigravity", "這台 Mac 沒找到 agy CLI。安裝並登入後，下一次匯出就會出現。");
  const pools = all.filter(o => (o.limits || []).length);
  if (!pools.length) return notice(w, d, "Antigravity 額度", color, "這次沒讀到 Antigravity 額度", "這台 Mac 找到了 agy，但查詢失敗。通常是沒登入：請在終端機執行 agy 登入一次。");
  const primary = busiestPool(pools);
  const otherPools = pools.filter(p => p !== primary);
  limitsLayout(w, d, family, {
    smallTitle: "Antigravity 額度",
    title: primary.models && family === "medium" ? "Antigravity 額度・" + primary.models : "Antigravity 方案額度",
    color, poolName: primary.models || null,
    main: primary.limits.slice(0, 2), extra: primary.limits.slice(2), otherPools,
  });
}

// ---- 各家：every plan's limits at a glance ----
// Claude's own limits first, then one pool per entry the Mac read from another tool's CLI (ChatGPT, Antigravity).
function poolSlug(s) {
  return String(s || "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "default";
}
function busiestPool(pools) {
  const top = pool => Math.max(-1, ...(pool.limits || []).map(limitPct));
  return pools.reduce((a, b) => !a || top(b) > top(a) ? b : a, null);
}
function planPools(d) {
  return [{ id: "claude", name: "Claude", label: "Claude", shortName: "Claude", models: null, plan: null, limits: mainLimits(d) }]
    .concat((d.others || []).map(o => ({
      id: o.models ? poolSlug(o.name) + "-" + poolSlug(o.models) : poolSlug(o.name),
      name: o.name,
      label: o.models ? o.name + " " + o.models : o.name,
      shortName: o.name === "ChatGPT" ? "Codex" : (o.models || o.name),
      models: o.models,
      plan: o.plan ? o.plan.charAt(0).toUpperCase() + o.plan.slice(1) : null,
      limits: o.limits || [],
    })));
}
function pageProvider(page) {
  if (page === codexPage || page === codexLimitsPage) return "codex";
  if (page === antigravityPage || page === antigravityLimitsPage || page === antigravityCostPage) return "antigravity";
  if (page === usagePage || page === limitsPage || page === costPage) return "claude";
  return "all";
}
// The two windows small and medium show as columns, so every pool's 每週 lines up (large lists every limit).
const WINDOWS = ["5 小時", "每週"];
function windows(pool) { return WINDOWS.map(c => pool.limits.find(x => x.label === c)); }
// 「04:12 重置」 under a day away, so it is still right when iOS redraws late; 「週一重置」 beyond; 「未使用」 for an idle pool.
function poolReset(x) {
  if (!x.resets && !x.percent) return "未使用";
  if (!canTick(x)) return resetText(x, true);
  return hhmm(x.resets) + " 重置";
}
// 「5 小時  42% ████░░░  還有 1:46:15」: one line per limit on the large page.
function poolRow(w, x, width) {
  const p = limitPct(x), r = w.addStack();
  r.centerAlignContent();
  const box = (bw, right) => { const s = r.addStack(); s.size = new Size(bw, 0); s.centerAlignContent(); if (right) s.addSpacer(); return s; };
  const lw = 38, pw = 34, rw = 96, bw = width - lw - pw - rw - 16;
  label(box(lw, true), x.label, 11, C.dim);
  label(box(pw, true), p + "%", 12, limitColor(p), "bold");
  r.addSpacer(8);
  addImg(r, progress(bw, p, limitColor(p), 6), bw, 6);
  r.addSpacer(8);
  const rs = box(rw, true);
  if (canTick(x)) {
    label(rs, "還有 ", 10, C.dim);
    liveDate(rs, new Date(x.resets), "timer", 10, C.dim, 36);
  } else label(rs, poolReset(x), 10, C.dim);
}
function othersPage(w, d, family) {
  if (!Array.isArray(d.others)) return oldData(w, "各家額度", d);
  const pools = planPools(d), cw = contentWidth(family);
  if (family === "small") {
    // A table: one row per pool, 5 小時 and 每週 in two columns; pools of one tool sit under its name.
    header(w, d, "各家");
    const colW = 32, nw = cw - colW * WINDOWS.length;
    w.addSpacer(4);
    const h = w.addStack();
    h.addSpacer(nw);
    WINDOWS.forEach(c => { const s = h.addStack(); s.size = new Size(colW, 0); s.addSpacer(); label(s, c, 8, C.dim); });
    pools.forEach((pool, i) => {
      if (pool.models && (i === 0 || pools[i - 1].name !== pool.name)) { w.addSpacer(3); label(w, pool.name, 9, C.dim, "bold"); }
      w.addSpacer(3);
      const r = w.addStack();
      r.centerAlignContent();
      const n = r.addStack();
      n.size = new Size(nw, 0);
      n.centerAlignContent();
      if (pool.models) n.addSpacer(4);
      if (limitCacheMins(pool.limits, d) > 0) {
        label(n, "舊", 8, C.warn, "bold");
        n.addSpacer(2);
      }
      label(n, pool.models || pool.name, 10, C.text, "bold");
      n.addSpacer();
      if (!pool.limits.length) return label(r, "沒讀到額度", 9, C.dim);
      windows(pool).forEach(x => {
        const p = x ? limitPct(x) : null;
        const s = r.addStack();
        s.size = new Size(colW, 0);
        s.addSpacer();
        label(s, p === null ? "–" : p + "%", 11, p === null ? C.dim : limitColor(p), "bold");
      });
    });
  } else if (family === "medium") {
    // One line per pool: its name (models or plan underneath), then two cells of 「5 小時 42%  04:12 重置」 over a bar.
    header(w, d, "各家方案額度");
    const tw = Math.floor(cw * 0.28), cellW = Math.floor((cw - tw - 12) / 2);
    pools.forEach((pool, i) => {
      if (i) w.addSpacer(); else w.addSpacer(6);
      const r = w.addStack();
      r.centerAlignContent();
      const t = r.addStack();
      t.size = new Size(tw, 0);
      t.layoutVertically();
      const cm = limitCacheMins(pool.limits, d);
      const sub = [pool.models, pool.plan].filter(Boolean).join(" ");
      if (cm > 0 && !sub) {
        const nh = t.addStack();
        nh.centerAlignContent();
        label(nh, pool.name, 11, C.text, "bold");
        nh.addSpacer(3);
        label(nh, "快取", 8, C.warn, "bold");
      } else {
        label(t, pool.name, 11, C.text, "bold");
        if (sub) label(t, cm > 0 ? sub + "・快取" : sub, 8, cm > 0 ? C.warn : C.dim);
      }
      if (!pool.limits.length) return label(r, "這次沒讀到額度", 9, C.dim);
      windows(pool).forEach((x, j) => {
        if (j) r.addSpacer(12);
        const c = r.addStack();
        c.size = new Size(cellW, 0);
        c.layoutVertically();
        if (!x) return;
        const p = limitPct(x);
        const top = c.addStack();
        top.centerAlignContent();
        label(top, x.label + " ", 9, C.dim);
        label(top, p + "%", 11, limitColor(p), "bold");
        const pv = pace(x, windowHours(x.label));
        if (pv !== null && pv >= 100) label(top, "↑", 9, C.bad, "bold");
        top.addSpacer();
        label(top, poolReset(x), 8, C.dim);
        c.addSpacer(2);
        addImg(c, progress(cellW, p, limitColor(p), 5), cellW, 5);
      });
    });
  } else {
    // Every pool with its rows; the pools spread over the height.
    header(w, d, "各家方案額度");
    pools.forEach((pool, i) => {
      if (i) w.addSpacer(); else w.addSpacer(10);
      const ph = w.addStack();
      ph.centerAlignContent();
      label(ph, pool.name + (pool.models ? "・" + pool.models : "") + (pool.plan ? " " + pool.plan : ""), 13, C.text, "bold");
      const cm = limitCacheMins(pool.limits, d);
      const hot = hottestPace(pool.limits);
      if (hot || cm) {
        ph.addSpacer();
        if (hot) {
          const txt = cm
            ? "⚠ " + shortWindowLabel(hot.x.label) + " " + hot.pace + "%"
            : "⚠ " + shortWindowLabel(hot.x.label) + "・" + (hot.deplete || "約 " + hot.pace + "%");
          label(ph, txt, 10, C.bad, "bold");
        }
        if (hot && cm) ph.addSpacer(4);
        if (cm) label(ph, "快取 " + formatAgeMins(cm, !!hot), 10, C.warn);
      }
      if (!pool.limits.length) return label(w, "這次沒讀到額度", 11, C.dim);
      pool.limits.forEach(x => { w.addSpacer(4); poolRow(w, x, cw); });
    });
  }
  if (!d.others.length) {
    w.addSpacer(S(6, 10));
    label(w, "這台 Mac 沒找到 Codex 或 Antigravity", S(9, 11), C.dim).lineLimit = 2;
  }
  w.addSpacer();
  if (family !== "small") return;
  // Small: highlight urgent pace overrun or cached pool age, else when the fullest limit frees up.
  let bestHot = null;
  for (const pool of pools) {
    const hot = hottestPace(pool.limits);
    if (hot && (!bestHot || hot.pace > bestHot.pace)) bestHot = { pool, ...hot };
  }
  const maxCache = Math.max(0, ...pools.map(p => limitCacheMins(p.limits, d)));
  if (bestHot) {
    label(w, "⚠ " + (bestHot.pool.models || bestHot.pool.name) + " " + shortWindowLabel(bestHot.x.label) + "・" + (bestHot.deplete || "約 " + bestHot.pace + "%"), 9, C.bad);
    return;
  }
  if (maxCache > 0) {
    label(w, "部分額度為 " + formatAgeMins(maxCache) + "快取", 9, C.warn);
    return;
  }
  let top = null;
  pools.forEach(pool => pool.limits.forEach(x => { if (limitPct(x) > (top ? limitPct(top.x) : 0)) top = { pool, x }; }));
  if (top) label(w, "最滿 " + (top.pool.models || top.pool.name) + " " + top.x.label + "・" + poolReset(top.x), 9, C.dim);
}

// ---- 半年熱力圖 ----
function calendarGrid(cal, weeks, width, gap, showMonths, hex = "#d97757") {
  const cell = (width - gap * (weeks - 1)) / weeks;
  const top = showMonths ? 13 : 0;
  const dc = newImage(width, top + cell * 7 + gap * 6);
  if (!cal || !cal.length) return dc.getImage();
  const today = new Date(cal[cal.length - 1][0] + "T12:00:00");
  const wd = (today.getDay() + 6) % 7;                   // Monday = 0
  const start = new Date(today.getTime() - ((weeks - 1) * 7 + wd) * 86400000);
  const byDate = {};
  cal.forEach(([day, v]) => { byDate[day] = v; });
  const nz = cal.map(x => x[1]).filter(v => v > 0).sort((a, b) => a - b);
  const q = f => nz.length ? nz[Math.min(nz.length - 1, Math.floor(nz.length * f))] : 1;
  const cuts = [q(0.25), q(0.5), q(0.75)];
  const alpha = v => v <= 0 ? 0 : v <= cuts[0] ? 0.3 : v <= cuts[1] ? 0.5 : v <= cuts[2] ? 0.75 : 1;
  dc.setFont(Font.systemFont(9));
  dc.setTextColor(C.dim);
  let lastMonth = -1;
  for (let col = 0; col < weeks; col++) {
    for (let row = 0; row < 7; row++) {
      const t = new Date(start.getTime() + (col * 7 + row) * 86400000);
      if (t > today) continue;
      const key = t.getFullYear() + "-" + String(t.getMonth() + 1).padStart(2, "0") + "-" + String(t.getDate()).padStart(2, "0");
      const a = alpha(byDate[key] || 0);
      fillRoundRect(dc, col * (cell + gap), top + row * (cell + gap), cell, cell, cell * 0.22, a ? new Color(hex, a) : C.track);
      if (showMonths && row === 0 && t.getMonth() !== lastMonth) {
        if (col > 0 && col < weeks - 1) dc.drawText((t.getMonth() + 1) + "月", new Point(col * (cell + gap), 0));
        lastMonth = t.getMonth();
      }
    }
  }
  return dc.getImage();
}

// ---- 鎖定畫面（iOS 16 以上：圓形、長方形、單行） ----
// iOS tints lock screen widgets itself, so everything is drawn in white.
function lockProviderInfo(d, provider) {
  if (provider === "codex") {
    const gpt = (d.others || []).find(o => o.name === "ChatGPT");
    const [five, week] = gpt ? windows(gpt) : [null, null];
    const daily = (d.codex && d.codex.daily) || [];
    const last = daily.length ? daily[daily.length - 1] : null;
    return {
      provider: "codex", title: "✻ Codex", shortName: "Codex", inlineName: "Codex", ringSub: "Codex",
      five, week, sub: last ? "最新 " + fmt(last[1]) : "", emptyMsg: "讀不到 Codex 額度",
    };
  }
  if (provider === "antigravity") {
    const pools = (d.others || []).filter(o => o.name === "Antigravity" && (o.limits || []).length);
    const primary = busiestPool(pools);
    const [five, week] = primary ? windows(primary) : [null, null];
    const short = (primary && primary.models) || "Agy";
    const today = d.antigravity && d.antigravity.today;
    return {
      provider: "antigravity", title: primary && primary.models ? "✻ Agy・" + primary.models : "✻ Antigravity",
      shortName: short, inlineName: "Agy", ringSub: short,
      five, week, sub: today ? "今天 " + fmt(today.actual) : "", emptyMsg: "讀不到 Agy 額度",
    };
  }
  const [five, week] = windows({ limits: mainLimits(d) });
  return {
    provider: "claude", title: "✻ Claude", shortName: "Claude", inlineName: "Claude", ringSub: "5 小時",
    five, week, sub: d.today ? "今天 " + fmt(d.today.actual) : "", emptyMsg: "讀不到 Claude 額度",
  };
}

function lockPage(w, d, family, provider = "all") {
  w.setPadding(0, 0, 0, 0);  // iOS draws no widget background on the lock screen
  const white = Color.white(), soft = new Color("#ffffff", 0.75);
  const renderSingle = info => {
    const five = info.five, week = info.week;
    const p5 = five ? limitPct(five) : null, pW = week ? limitPct(week) : null;
    if (family === "accessoryInline") {
      const parts = [];
      if (five) parts.push("5h " + p5 + "%");
      if (week) parts.push("週 " + pW + "%");
      const prefix = info.provider === "claude" ? "" : info.inlineName + " ";
      const fallback = info.provider === "claude" ? (d.today ? fmt(d.today.actual) + " token" : info.emptyMsg) : (info.sub ? info.inlineName + " " + info.sub : info.emptyMsg);
      label(w, "✻ " + (parts.length ? prefix + parts.join("・") : fallback), 12, white);
      return;
    }
    if (family === "accessoryCircular") {
      w.addAccessoryWidgetBackground = true;
      const val = p5 ?? pW;
      const r = w.addStack();
      r.addSpacer();
      addImg(r, ring(56, val || 0, white, { lw: 56 * 0.12, track: new Color("#ffffff", 0.3), text: val === null ? "—" : val + "%",
        sub: info.ringSub, fontScale: 0.28, subScale: 0.13, subColor: white }), 56, 56);
      r.addSpacer();
      return;
    }
    const h = w.addStack();
    h.centerAlignContent();
    label(h, info.title, 12, white, "bold");
    h.addSpacer();
    w.addSpacer(2);
    const barLimit = five || week;
    if (barLimit) {
      const barPct = five ? p5 : pW;
      const r = w.addStack();
      r.centerAlignContent();
      label(r, barLimit.label + " " + barPct + "%", 12, white, "bold");
      r.addSpacer();
      if (canTick(barLimit)) liveDate(r, new Date(barLimit.resets), "timer", 11, soft, 46);
      w.addSpacer(3);
      addImg(w, progress(150, barPct, white, 5, new Color("#ffffff", 0.3)), 150, 5);
      w.addSpacer(3);
    } else {
      label(w, info.emptyMsg, 11, soft);
      w.addSpacer(3);
    }
    const tail = [five && week ? "每週 " + pW + "%" : "", info.sub].filter(Boolean).join("・");
    if (tail) label(w, tail, 11, soft);
  };

  if (provider !== "all") return renderSingle(lockProviderInfo(d, provider));
  const entries = ["claude", "codex", "antigravity"].map(p => lockProviderInfo(d, p)).filter(e => e.five || e.week);
  if (entries.length <= 1) return renderSingle(entries[0] || lockProviderInfo(d, "claude"));

  const score = e => e.five ? limitPct(e.five) : limitPct(e.week);
  if (family === "accessoryInline") {
    label(w, "✻ " + entries.map(e => e.inlineName + " " + score(e) + "%").join("・"), 12, white);
    return;
  }
  if (family === "accessoryCircular") {
    w.addAccessoryWidgetBackground = true;
    const top = entries.reduce((a, b) => score(b) > score(a) ? b : a);
    const r = w.addStack();
    r.addSpacer();
    addImg(r, ring(56, score(top), white, { lw: 56 * 0.12, track: new Color("#ffffff", 0.3), text: score(top) + "%",
      sub: top.shortName, fontScale: 0.28, subScale: 0.13, subColor: white }), 56, 56);
    r.addSpacer();
    return;
  }
  const h = w.addStack();
  h.centerAlignContent();
  label(h, "✻ AI 額度", 11, white, "bold");
  h.addSpacer();
  const ticking = entries.map(e => e.five).filter(canTick).sort((a, b) => limitPct(b) - limitPct(a))[0];
  if (ticking) liveDate(h, new Date(ticking.resets), "timer", 10, soft, 44);
  w.addSpacer(3);
  entries.slice(0, 3).forEach((e, i) => {
    if (i) w.addSpacer(2);
    const r = w.addStack();
    r.centerAlignContent();
    const box = (bw, fn) => { const s = r.addStack(); s.size = new Size(bw, 0); s.centerAlignContent(); fn(s); };
    box(52, s => label(s, e.shortName, 10, white, "bold"));
    box(54, s => label(s, e.five ? "5h " + limitPct(e.five) + "%" : "5h –", 10, white));
    r.addSpacer();
    label(r, e.week ? "週 " + limitPct(e.week) + "%" : "週 –", 10, soft);
  });
}

// A sentence for Siri / Shortcuts: limits with time left, then today's token use.
function speakWindow(x) {
  let s = x.label + "用了百分之" + limitPct(x);
  if (canTick(x)) {
    const ms = new Date(x.resets) - Date.now();
    s += ms < 60000 ? "，不到 1 分後重置" : "，" + formatLeftMins(Math.round(ms / 60000)) + "後重置";
  }
  return s;
}
function spokenSummary(d, provider = "all") {
  if (!d) return "現在讀不到用量資料。";
  if (provider === "claude") {
    const parts = mainLimits(d).map(speakWindow);
    if (d.today) parts.push("今天用了 " + fmt(d.today.actual) + " token");
    return parts.length ? "Claude 狀態：" + parts.join("；") + "。" : "目前讀不到 Claude 狀態。";
  }
  if (provider === "codex") {
    const gpt = (d.others || []).find(o => o.name === "ChatGPT");
    const parts = gpt ? (gpt.limits || []).map(speakWindow) : [];
    const daily = (d.codex && d.codex.daily) || [];
    if (daily.length) {
      const [date, total] = daily[daily.length - 1];
      parts.push((d.range && date === d.range[1] ? "今天" : md(date) + " ") + "用了 " + fmt(total) + " token");
    }
    return parts.length ? "Codex 狀態：" + parts.join("；") + "。" : "目前讀不到 Codex 狀態。";
  }
  const agyPools = (d.others || []).filter(o => o.name === "Antigravity" && (o.limits || []).length);
  const activeAgy = agyPools.filter(p => p.limits.some(x => limitPct(x) > 0));
  const chosenAgy = activeAgy.length ? activeAgy : agyPools.slice(0, 1);
  if (provider === "antigravity") {
    const parts = chosenAgy.map(p => (p.models ? p.models + " " : "") + p.limits.slice(0, 2).map(speakWindow).join("，"));
    if (d.antigravity && d.antigravity.today) parts.push("今天用了 " + fmt(d.antigravity.today.actual) + " token");
    return parts.length ? "Antigravity 狀態：" + parts.join("；") + "。" : "目前讀不到 Antigravity 狀態。";
  }
  const hasOthers = (d.others || []).some(o => (o.limits || []).length);
  if (!hasOthers) return spokenSummary(d, "claude");
  const parts = [];
  const claude = mainLimits(d);
  if (claude.length) parts.push("Claude " + claude.map(speakWindow).join("，"));
  const gpt = (d.others || []).find(o => o.name === "ChatGPT" && (o.limits || []).length);
  if (gpt) parts.push("ChatGPT " + gpt.limits.slice(0, 2).map(speakWindow).join("，"));
  chosenAgy.forEach(p => parts.push("Antigravity " + (p.models ? p.models + " " : "") + p.limits.slice(0, 2).map(speakWindow).join("，")));
  if (!parts.length) return spokenSummary(d, "claude");
  return "AI 狀態：" + parts.join("；") + "。";
}

function modelName(m) {
  const s = String(m).replace(/(?:-\d{8}|\[[^\]]+\])+$/, "");
  if (s.startsWith("claude-")) {
    const x = s.slice(7).split("-");
    const famIdx = x.findIndex(p => /^[a-z]+$/i.test(p));
    if (famIdx > 0) {
      const fam = x[famIdx].charAt(0).toUpperCase() + x[famIdx].slice(1);
      return fam + " " + x.slice(0, famIdx).join(".");
    }
    return x[0].charAt(0).toUpperCase() + x[0].slice(1) + (x.length > 1 ? " " + x.slice(1).join(".") : "");
  }
  return s.replace(/-preview$/, "").split("-").map(w => w.toLowerCase() === "gpt" ? "GPT" : w.charAt(0).toUpperCase() + w.slice(1)).join(" ");
}
// ---- 費用：照 API 牌價換算的費用（近 30 天，與訂閱月費比較） ----
// costs: daily [[date, usd]] × 30, models [[model, usd]], months [[YYYY-MM, usd, days with data]]
function costLayout(w, d, family, u) {
  const c = u.costs, total = u.total, noCache = u.noCache, plan = u.plan;
  const times = total / plan >= 10 ? Math.round(total / plan) : Math.round(total / plan * 10) / 10;
  const lastDay = c.daily[c.daily.length - 1];
  const today = lastDay ? lastDay[1] : 0;
  const month = lastDay && (c.months || []).find(x => x[0] === lastDay[0].slice(0, 7));
  const vals = c.daily.map(x => x[1]);
  // Prices come from the official pricing page (read by the Mac at most once a day), else the built-in table.
  const priceDate = c.prices && c.prices.fetched ? md(c.prices.fetched.slice(0, 10)) : "";
  const priceErr = c.prices && c.prices.error && family !== "small" ? "（更新失敗）" : "";
  const priceNote = (priceDate ? "API 牌價 " + priceDate + " 更新" : "內建 API 牌價") + priceErr;
  const saved = Math.max(0, noCache - total);
  if (family === "small") {
    header(w, d, u.smallTitle, u.color);
    w.addSpacer(6);
    label(w, "近 30 天 API 估價", 10, u.color, "bold");
    label(w, usd(total), 26, C.text, "round");
    label(w, "是 $" + plan + " 方案的 " + times + " 倍", 9, C.dim);
    w.addSpacer();
    const cw = contentWidth(family);
    addImg(w, bars(vals, u.color, cw, 22), cw, 22);
    w.addSpacer(4);
    label(w, "今天 " + usd(today) + "・" + priceNote, 9, C.dim);
    return;
  }
  const cw = contentWidth(family);
  header(w, d, u.name + "（API 估價）", u.color);
  w.addSpacer(family === "large" ? 10 : 6);
  tiles(w, [
    ["近 30 天", usd(total), "$" + plan + " 方案的 " + times + " 倍", u.color],
    ["今天", usd(today), month ? "本月 " + usd(month[1]) : "", u.color],
    ["快取省下", usd(saved), "沒快取要 " + usd(noCache), C.cache],
  ], cw);
  const n = c.daily.length, ticks = n ? [...new Set([0, Math.floor(n / 2), n - 1])].map(i => [i, md(c.daily[i][0])]) : [];
  if (family === "medium") {
    w.addSpacer(6);
    addImg(w, bars(vals, u.color, cw, 26, undefined, ticks), cw, 38);
    w.addSpacer(3);
    label(w, priceNote + "；訂閱方案每月 $" + plan + "，不按 token 計費", 9, C.dim);
    w.addSpacer();
    return;
  }
  w.addSpacer(12);
  label(w, "每日估價（" + priceNote + "；訂閱不按 token 計費）", 12, C.dim, "bold");
  w.addSpacer(5);
  addImg(w, bars(vals, u.color, cw, 32, undefined, ticks), cw, 44);
  w.addSpacer(8);
  label(w, "各模型（近 30 天）", 12, C.dim, "bold");
  w.addSpacer(5);
  const ml = (c.models || []).slice(0, 3).map(([m, v]) => [modelName(m), v]);
  if (ml.length) addImg(w, rankBars(ml, cw, 19, u.nameW || 96, usd, 12, u.color), cw, 19 * ml.length);
  w.addSpacer(8);
  label(w, "各月份（有紀錄的天數）", 12, C.dim, "bold");
  w.addSpacer(5);
  const mo = (c.months || []).slice(-3).reverse().map(([k, v, days]) => [Number(k.slice(5)) + " 月・" + days + " 天", v]);
  if (mo.length) addImg(w, rankBars(mo, cw, 19, 96, usd, 12, u.color), cw, 19 * mo.length);
  w.addSpacer();
}
function costPage(w, d, family) {
  const c = d.costs;
  if (!c || !c.daily) return oldData(w, "Claude 費用", d);
  costLayout(w, d, family, {
    name: "Claude 費用", smallTitle: "Claude 費用", color: C.actual,
    total: d.cost_usd || 0, noCache: d.cost_nocache_usd || 0, plan: SETTINGS.planUSD || 100, costs: c,
  });
}
function antigravityCostPage(w, d, family) {
  const x = d.antigravity;
  if (x === undefined || (x && x.costs === undefined)) return oldData(w, "Antigravity 費用", d);
  if (!x || !x.daily.length) return notice(w, d, "Antigravity 費用", new Color(ANTIGRAVITY), ...(x
    ? ["還沒有 Antigravity 費用", "這台 Mac 還沒有可估算的本機對話紀錄，用 Antigravity 對話後就會出現。"]
    : ["沒找到 Antigravity", "這台 Mac 沒找到 agy CLI。安裝並使用後，下一次匯出就會出現。"]));
  costLayout(w, d, family, {
    name: "Antigravity 費用", smallTitle: "Antigravity 費用", color: new Color(ANTIGRAVITY), nameW: 132,
    total: x.cost_usd || 0, noCache: x.cost_nocache_usd || 0, plan: SETTINGS.agyPlanUSD || 20, costs: x.costs,
  });
}

// ---------- 通知、提醒事項、行事曆、版本檢查（每次腳本執行時順便做；任何一項失敗都不影響小工具） ----------
async function notify(id, title, body, opts) {
  const n = new Notification();
  n.identifier = id;
  n.title = title;
  n.body = body;
  n.threadIdentifier = "ai-usage";
  n.sound = (opts && opts.sound) || "default";
  if (opts && opts.at) n.setTriggerDate(opts.at);
  await n.schedule();
}
async function sideEffects(d) {
  if (!d || !memoLoad.ok) return;
  const now = Date.now();
  MEMO.highForMap = MEMO.highForMap || {};
  MEMO.weeklyHighForMap = MEMO.weeklyHighForMap || {};
  MEMO.reminderForMap = MEMO.reminderForMap || {};
  MEMO.eventForMap = MEMO.eventForMap || {};
  if (MEMO.highFor && !MEMO.highForMap.claude) MEMO.highForMap.claude = MEMO.highFor;
  if (MEMO.reminderFor && !MEMO.reminderForMap.claude) MEMO.reminderForMap.claude = MEMO.reminderFor;
  if (MEMO.eventFor && !MEMO.eventForMap.claude) MEMO.eventForMap.claude = MEMO.eventFor;

  const activeResetIds = new Set();
  for (const pool of planPools(d)) {
    const [five, week] = windows(pool);
    // 1. Reset reminders are scheduled ahead for the exact reset time (same identifier = rescheduled, not duplicated).
    for (const [x, suffix] of [[five, "5h"], [week, "week"]]) {
      const id = pool.id + "-reset-" + suffix;
      try {
        if (SETTINGS.notifyReset && x && x.resets && new Date(x.resets) > now && x.percent > 0) {
          await notify(id, pool.label + " " + x.label + "額度回滿了", "剛重置，可以繼續放心用。", { at: new Date(x.resets), sound: "complete" });
          activeResetIds.add(id);
        } else await Notification.removePending([id]);
      } catch (e) { console.log("排定重置通知失敗：" + e); }
    }
    // 2. High use: once per 5-hour and weekly window per provider pool (daily cap when resets is missing).
    const highBody = x => {
      const dep = depleteText(x, windowHours(x.label));
      return [resetText(x, false) || "已達門檻", dep ? "照目前速度" + dep : ""].filter(Boolean).join("；") + "。";
    };
    const key = five && (five.resets || "day:" + (five.at ? String(five.at).slice(0, 10) : localDay(now)));
    if (SETTINGS.notifyHigh && five && key && limitPct(five) >= SETTINGS.highAt && MEMO.highForMap[pool.id] !== key) {
      try {
        await notify(pool.id + "-high", pool.label + " 5 小時額度用了 " + limitPct(five) + "%", highBody(five), {});
        MEMO.highForMap[pool.id] = key;
      } catch (e) { console.log("高用量通知失敗：" + e); }
    }
    const wkey = week && (week.resets || "day:" + (week.at ? String(week.at).slice(0, 10) : localDay(now)));
    if (SETTINGS.notifyWeeklyHigh && week && wkey && limitPct(week) >= SETTINGS.highAt && MEMO.weeklyHighForMap[pool.id] !== wkey) {
      try {
        await notify(pool.id + "-high-week", pool.label + " 每週額度用了 " + limitPct(week) + "%", highBody(week), {});
        MEMO.weeklyHighForMap[pool.id] = wkey;
      } catch (e) { console.log("每週高用量通知失敗：" + e); }
    }
    // 3. Reminders and calendar (asks for permission the first time; turn on in the settings page).
    if (SETTINGS.weeklyReminder && week && wkey && limitPct(week) >= SETTINGS.highAt && MEMO.reminderForMap[pool.id] !== wkey) {
      try {
        const r = new Reminder();
        r.title = pool.label + " 每週額度已用 " + limitPct(week) + "%";
        r.notes = resetText(week, false);
        r.dueDate = new Date(now + 60 * 60 * 1000);
        r.calendar = await Calendar.defaultForReminders();
        r.save();
        MEMO.reminderForMap[pool.id] = wkey;
      } catch (e) { console.log("建立提醒事項失敗：" + e); }
    }
    if (SETTINGS.calendarReset && week && week.resets && new Date(week.resets) > now && MEMO.eventForMap[pool.id] !== week.resets) {
      try {
        const ev = new CalendarEvent();
        ev.title = pool.label + " 每週額度重置";
        ev.startDate = new Date(week.resets);
        ev.endDate = new Date(new Date(week.resets).getTime() + 15 * 60 * 1000);
        ev.calendar = await Calendar.defaultForEvents();
        ev.save();
        MEMO.eventForMap[pool.id] = week.resets;
      } catch (e) { console.log("寫入行事曆失敗：" + e); }
    }
  }
  const staleResetIds = (MEMO.scheduledResets || []).filter(id => !activeResetIds.has(id));
  if (staleResetIds.length) {
    try { await Notification.removePending(staleResetIds); } catch (e) { console.log("清除過期通知失敗：" + e); }
  }
  MEMO.scheduledResets = [...activeResetIds];
  // 5. New version on GitHub? Only reads a tiny text file, at most every 12 hours; nothing is sent.
  if (SETTINGS.checkUpdates && (!MEMO.checkedAt || now - MEMO.checkedAt > 12 * 3600 * 1000)) {
    await checkUpdate();
  }
  writeMemo();
}
async function checkUpdate() {
  try {
    const r = new Request("https://raw.githubusercontent.com/" + REPO + "/main/VERSION");
    r.timeoutInterval = 8;
    const v = (await r.loadString()).trim();
    if (/^\d{4}\.\d{1,2}\.\d{1,2}(\.\d+)?$/.test(v)) {
      MEMO.latest = v;
      MEMO.checkedAt = Date.now();
      return { ok: true, latest: v };
    }
    return { ok: false, err: "版本格式無效" };
  } catch (e) {
    console.log("檢查更新失敗：" + e);
    return { ok: false, err: String(e) };
  }
}
function newer(a, b) {  // is version a newer than b?
  const x = String(a || "").split(".").map(Number), y = String(b || "").split(".").map(Number);
  for (let i = 0; i < Math.max(x.length, y.length); i++) if ((x[i] || 0) !== (y[i] || 0)) return (x[i] || 0) > (y[i] || 0);
  return false;
}
function hasUpdate() { return SETTINGS.checkUpdates && newer(MEMO.latest, VERSION); }

// Replace this script with the newest one from GitHub (only when you tap it in the settings page).
async function selfUpdate() {
  const r = new Request("https://raw.githubusercontent.com/" + REPO + "/main/ios/" + encodeURIComponent(MAIN_SCRIPT + ".js"));
  r.timeoutInterval = 20;
  const code = await r.loadString();
  if (!code.includes("Script.setWidget") || !code.includes("const VERSION")) throw new Error("下載的內容不像這個小工具");
  // A page copy ("AI Token 用量・Claude 費用") updates the main script; the Mac rewrites the copies from it.
  const own = module.filename;
  const isCopy = fm.fileName(own).includes("・");
  const target = isCopy ? fm.joinPath(fm.documentsDirectory(), MAIN_SCRIPT + ".js") : own;
  fm.writeString(target, code);
  return { isCopy };
}

// ---------- App 裡的總覽、明細與設定頁 ----------
async function info(title, message) {
  const a = new Alert();
  a.title = title;
  a.message = message;
  a.addAction("好");
  await a.present();
}
function overviewAgeText(d) {
  if (!d || !d.generated) return "";
  const gen = new Date(d.generated);
  const mins = Math.max(0, Math.round((Date.now() - gen.getTime()) / 60000));
  const rel = mins < 1 ? "剛剛" : mins < 60 ? mins + " 分鐘前" : mins < 1440 ? Math.floor(mins / 60) + " 小時前" : shortTime(d.generated);
  return rel + "（" + shortTime(d.generated) + "）" + (mins > 90 ? "・⚠ 資料已超過 90 分鐘" : "");
}
async function appPage(initialData) {
  const t = new UITable();
  t.showSeparators = true;
  let data = initialData;
  const initParam = (typeof args !== "undefined" && args.widgetParameter) || pageFromName();
  const initProv = pageProvider(pickPage(initParam));
  let view = initProv === "all" ? "overview" : initProv;
  const save = () => writeJSON(SETTINGS_PATH, SETTINGS);
  const header = text => { const r = new UITableRow(); r.isHeader = true; r.addText(text); t.addRow(r); };
  const action = (title, sub, fn, dismiss) => {
    const r = new UITableRow();
    r.height = sub ? 60 : 44;
    r.addText(title, sub || undefined);
    r.dismissOnSelect = !!dismiss;
    r.onSelect = async () => { await fn(); render(); };
    t.addRow(r);
  };
  const metricRow = (title, sub, value, valSub, opts = {}) => {
    const r = new UITableRow();
    r.height = (sub || valSub) ? 58 : 44;
    const l = r.addText(title, sub || undefined);
    l.widthWeight = 64;
    if (opts.titleColor) l.titleColor = opts.titleColor;
    if (sub) l.subtitleColor = opts.subColor || BASE_COLORS.dim;
    const v = r.addText(value, valSub || undefined);
    v.widthWeight = 36;
    v.rightAligned();
    if (opts.valueColor) v.titleColor = opts.valueColor;
    if (valSub) v.subtitleColor = BASE_COLORS.dim;
    if (opts.onSelect) {
      r.dismissOnSelect = false;
      r.onSelect = async () => { await opts.onSelect(); render(); };
    }
    t.addRow(r);
  };
  const toggle = (key, title, sub) => action((SETTINGS[key] ? "☑︎  " : "☐  ") + title, sub, () => { SETTINGS[key] = !SETTINGS[key]; save(); });
  const preview = async (page, fam) => {
    try {
      BIG = fam === "large";
      const w = build(page, data, fam);
      if (fam === "accessoryRectangular") await w.presentAccessoryRectangular();
      else if (fam === "accessoryCircular") await w.presentAccessoryCircular();
      else if (fam === "small") await w.presentSmall();
      else if (fam === "medium") await w.presentMedium();
      else await w.presentLarge();
    } finally {
      Object.assign(C, BASE_COLORS);
    }
  };
  // One row per page: its name, then 小／中／大 buttons that open that size's preview.
  const sizeRow = (name, page) => {
    const r = new UITableRow();
    r.height = 48;
    const n = r.addText(name);
    n.widthWeight = 40;
    [["小", "small"], ["中", "medium"], ["大", "large"]].forEach(([lbl, fam]) => {
      const b = r.addButton(lbl);
      b.widthWeight = 20;
      b.centerAligned();
      b.onTap = async () => { await preview(page, fam); render(); };
    });
    t.addRow(r);
  };
  const lockRow = (name, fam) => {
    const r = new UITableRow();
    r.height = 48;
    const n = r.addText(name);
    n.widthWeight = 36;
    [["各家", othersPage], ["Claude", usagePage], ["Codex", codexPage], ["Agy", antigravityPage]].forEach(([lbl, pg]) => {
      const b = r.addButton(lbl);
      b.widthWeight = 16;
      b.centerAligned();
      b.onTap = async () => { await preview(pg, fam); render(); };
    });
    t.addRow(r);
  };
  const addNavRow = () => {
    const r = new UITableRow();
    r.height = 44;
    const hasCodex = data && (data.codex || (data.others || []).some(o => o.name === "ChatGPT"));
    const hasAgy = data && (data.antigravity || (data.others || []).some(o => o.name === "Antigravity"));
    const tabs = [["overview", "總覽", 18], ["claude", "Claude", 24]];
    if (hasCodex || view === "codex") tabs.push(["codex", "Codex", 22]);
    if (hasAgy || view === "antigravity") tabs.push(["antigravity", "Agy", 18]);
    tabs.push(["settings", "設定", 18]);
    tabs.forEach(([id, lbl, wgt]) => {
      const b = r.addButton((view === id ? "● " : "") + lbl);
      b.widthWeight = wgt;
      b.centerAligned();
      b.onTap = () => { view = id; render(); };
    });
    t.addRow(r);
  };
  const renderLimitSection = (sectionTitle, limits, emptyMsg, d) => {
    header(sectionTitle);
    const cm = limitCacheMins(limits, d);
    if (cm > 0) metricRow("沿用舊快取", "本次查詢失敗，暫時顯示先前記錄", formatAgeMins(cm), undefined, { titleColor: BASE_COLORS.warn, valueColor: BASE_COLORS.warn });
    if (!limits || !limits.length) return action(emptyMsg, null, () => {});
    const now = Date.now();
    limits.forEach(x => {
      const p = limitPct(x), wh = windowHours(x.label), pv = pace(x, wh);
      const dep = pv !== null && pv >= 100 ? depleteText(x, wh) : null;
      const resetInfo = resetText(x, false) || (x.percent ? (x.at ? shortTime(x.at) + " 紀錄" : "") : "未使用");
      const paceInfo = pv !== null ? "照這速度約 " + pv + "%" + (dep ? "（" + dep + "）" : "") : "";
      const sub = [resetInfo, paceInfo].filter(Boolean).join("・");
      const valSub = x.resets && new Date(x.resets) > now ? resetText(x, true) : undefined;
      metricRow(x.label, sub || undefined, p + "%", valSub, { valueColor: limitColor(p), subColor: dep ? BASE_COLORS.bad : undefined });
    });
  };
  const renderSplitRows = (L, T, prev, lifetime, peak, streak, best, vsReplies, lifeSub) => {
    const lt = L?.total || 0, la = L?.actual || 0, lc = L?.cache || 0, pt = prev?.total || 0;
    const vs = change(lt, pt);
    const cacheShare = lt ? Math.round(lc / lt * 1000) / 10 : 0;
    metricRow("總計", [vs ? "比前 30 天 " + vs : "前 30 天沒用", L?.replies != null ? "共 " + L.replies.toLocaleString("en-US") + " 則回覆" : ""].filter(Boolean).join("・"),
      fmt(lt), "實際 " + fmt(la));
    metricRow("未快取輸入", "今天 " + fmt(T?.input || 0), fmt(L?.input || 0), undefined);
    metricRow(vsReplies ? "輸出（含思考）" : "輸出", "今天 " + fmt(T?.output || 0), fmt(L?.output || 0), undefined);
    if (!vsReplies || (L?.cache_write || 0) > 0) metricRow("快取寫入", "今天 " + fmt(T?.cache_write || 0), fmt(L?.cache_write || 0), undefined);
    metricRow("快取讀取", "今天 " + fmt(T?.cache_read || 0) + "・快取占比 " + cacheShare + "%", fmt(L?.cache_read || 0), undefined);
    metricRow("累計與紀錄", "單日最高 " + fmt(peak || 0) + "・連用 " + (streak || 0) + " 天（最長 " + (best || 0) + " 天）", fmt(lifetime || 0), lifeSub || undefined);
  };
  const renderCostSections = (c, total, noCache, plan, color) => {
    if (!c) return;
    header("近 30 天各模型費用（前 5 名）");
    const saved = Math.max(0, noCache - total);
    const times = total / plan >= 10 ? Math.round(total / plan) : Math.round(total / plan * 10) / 10;
    const priceDate = c.prices && c.prices.fetched ? md(c.prices.fetched.slice(0, 10)) : "";
    const priceNote = (priceDate ? "API 牌價 " + priceDate + " 更新" : "內建 API 牌價") + (c.prices && c.prices.error ? "（⚠ 更新失敗：" + c.prices.error + "）" : "");
    metricRow("近 30 天估價", "沒快取要 " + usd(noCache) + "・快取省下 " + usd(saved) + "・" + priceNote,
      usd(total), "$" + plan + " 方案的 " + times + " 倍", { valueColor: color });
    (c.models || []).forEach(([m, v]) => {
      const share = total > 0 ? Math.round(v / total * 1000) / 10 : 0;
      metricRow(modelName(m), m + "・占比 " + share + "%", usd(v), undefined);
    });
    if ((c.months || []).length) {
      header("近 6 個月費用歷史");
      c.months.slice(-6).reverse().forEach(([ym, v, days]) => {
        const avg = days ? "・日均 " + usd(v / days) : "";
        metricRow(ym, days + " 天有紀錄" + avg, usd(v), undefined);
      });
    }
  };
  const refreshAction = () => action("重新讀取 iCloud 資料", "重新下載 ai-usage.json 並刷新畫面", async () => {
    const fresh = await loadData();
    if (fresh) {
      data = fresh;
      try { await sideEffects(data); } catch (e) { console.log(e); }
    } else {
      await info("讀不到新資料", "iCloud 可能還在同步，暫時保留目前畫面。");
    }
  });
  const renderOverview = () => {
    if (!data) {
      header("總覽");
      action("暫時讀不到用量資料", "iCloud 可能還在同步，請點下方重新讀取或前往設定頁檢查", () => {});
      refreshAction();
      action("設定與小工具預覽 ›", "預覽 9 頁尺寸、通知、主題、方案月費與更新", () => { view = "settings"; });
      return;
    }
    header("方案額度・" + overviewAgeText(data));
    planPools(data).forEach(pool => {
      const target = pool.name === "Claude" ? "claude" : pool.name === "ChatGPT" ? "codex" : "antigravity";
      const heading = pool.name + (pool.models ? "・" + pool.models : "") + (pool.plan ? " " + pool.plan : "");
      const cm = limitCacheMins(pool.limits, data);
      const title = heading + (cm > 0 ? "・快取 " + formatAgeMins(cm) : "");
      if (!pool.limits.length) {
        metricRow(title, "這次沒讀到額度", "–", "明細 ›", { valueColor: BASE_COLORS.dim, onSelect: () => { view = target; } });
        return;
      }
      const sum = pool.limits.map(x => x.label + " " + limitPct(x) + "%（" + limitResetShort(x) + "）").join("｜");
      const hot = hottestPace(pool.limits);
      const sub = hot ? sum + "・⚠ " + shortWindowLabel(hot.x.label) + (hot.deplete || "約 " + hot.pace + "%") : sum;
      const maxP = Math.max(...pool.limits.map(limitPct));
      metricRow(title, sub, maxP + "%", "明細 ›", { valueColor: limitColor(maxP), subColor: hot ? BASE_COLORS.bad : undefined, onSelect: () => { view = target; } });
    });
    header("近 30 天用量與估價");
    const cCachePct = data.last30 && data.last30.total ? Math.round(data.last30.cache / data.last30.total * 1000) / 10 : 0;
    const cSaved = Math.max(0, (data.cost_nocache_usd || 0) - (data.cost_usd || 0));
    metricRow("Claude", "實際 " + fmt(data.last30.actual) + "・快取 " + cCachePct + "%・今天 " + fmt(data.today ? data.today.total : 0),
      fmt(data.last30.total), "估 " + usd(data.cost_usd || 0) + "（省 " + usd(cSaved) + "）",
      { valueColor: BASE_COLORS.actual, onSelect: () => { view = "claude"; } });
    if (data.codex) {
      const cx = data.codex;
      if (cx.daily && cx.daily.length) {
        const c30 = cx.daily.slice(-30).reduce((s, v) => s + v[1], 0);
        const [lastD, lastT] = cx.daily[cx.daily.length - 1];
        const sub = "最新 " + md(lastD) + " " + fmt(lastT) + (cx.streak != null ? "・連用 " + cx.streak + " 天" : "");
        metricRow("Codex", sub, fmt(c30), cx.lifetime != null ? "累計 " + fmt(cx.lifetime) : "明細 ›",
          { valueColor: new Color(CODEX), onSelect: () => { view = "codex"; } });
      } else {
        metricRow("Codex", "還沒有每日紀錄", "–", "明細 ›", { valueColor: BASE_COLORS.dim, onSelect: () => { view = "codex"; } });
      }
    }
    if (data.antigravity) {
      const ax = data.antigravity;
      if (ax.daily && ax.daily.length) {
        const aCachePct = ax.last30 && ax.last30.total ? Math.round(ax.last30.cache / ax.last30.total * 1000) / 10 : 0;
        const aSaved = Math.max(0, (ax.cost_nocache_usd || 0) - (ax.cost_usd || 0));
        metricRow("Antigravity", "實際 " + fmt(ax.last30.actual) + "・快取 " + aCachePct + "%・今天 " + fmt(ax.today ? ax.today.total : 0),
          fmt(ax.last30.total), "估 " + usd(ax.cost_usd || 0) + "（省 " + usd(aSaved) + "）",
          { valueColor: new Color(ANTIGRAVITY), onSelect: () => { view = "antigravity"; } });
      } else {
        metricRow("Antigravity", "還沒有本機紀錄", "–", "明細 ›", { valueColor: BASE_COLORS.dim, onSelect: () => { view = "antigravity"; } });
      }
    }
    if (data.antigravity && data.antigravity.daily && data.antigravity.daily.length) {
      const totalCost = (data.cost_usd || 0) + (data.antigravity.cost_usd || 0);
      const totalSaved = cSaved + Math.max(0, (data.antigravity.cost_nocache_usd || 0) - (data.antigravity.cost_usd || 0));
      metricRow("近 30 天估價合計（Claude＋Antigravity）", "快取共省下 " + usd(totalSaved),
        usd(totalCost), "訂閱月費 $" + ((SETTINGS.planUSD || 100) + (SETTINGS.agyPlanUSD || 20)));
    }
    header("操作");
    refreshAction();
    action("設定與小工具預覽 ›", "預覽 9 頁尺寸、通知、主題、方案月費與更新", () => { view = "settings"; });
  };
  const renderClaude = () => {
    if (!data) return action("暫時讀不到用量資料", "iCloud 可能還在同步，請回總覽重新讀取。", () => { view = "overview"; });
    renderLimitSection("Claude 方案額度", data.limits || [], "這次沒讀到 Claude 額度", data);
    const rangeLbl = data.range && data.range.length === 2 ? md(data.range[0]) + "～" + md(data.range[1]) : "近 30 天";
    header("近 30 天 Token 明細（" + rangeLbl + "）");
    renderSplitRows(data.last30, data.today, data.prev30, data.lifetime, data.peak, data.streak, data.best_streak, false,
      ledgerLifetimeSub(data.active_days, data.since, data.calendar, data.range?.[1]));
    renderCostSections(data.costs, data.cost_usd || 0, data.cost_nocache_usd || 0, SETTINGS.planUSD || 100, BASE_COLORS.actual);
  };
  const renderCodex = () => {
    if (!data) return action("暫時讀不到用量資料", "iCloud 可能還在同步，請回總覽重新讀取。", () => { view = "overview"; });
    const gpt = (data.others || []).find(o => o.name === "ChatGPT");
    const plan = gpt && gpt.plan ? "・" + gpt.plan.charAt(0).toUpperCase() + gpt.plan.slice(1) : "";
    renderLimitSection("ChatGPT 方案額度" + plan, gpt ? gpt.limits || [] : [], "讀不到 ChatGPT 額度（請在 Mac 終端機執行 codex 登入）", data);
    header("Codex 帳號用量（UTC）");
    const cx = data.codex;
    if (!cx || !cx.daily || !cx.daily.length) {
      return action(cx ? "還沒有每日紀錄" : "讀不到 Codex 用量", cx ? "用過一兩天後就會出現。" : "請在 Mac 裝好 Codex CLI 並登入。", () => {});
    }
    const last30 = cx.daily.slice(-30).reduce((s, v) => s + v[1], 0);
    const prev30 = cx.daily.slice(-60, -30).reduce((s, v) => s + v[1], 0);
    const vs = change(last30, prev30);
    const [lastD, lastT] = cx.daily[cx.daily.length - 1];
    metricRow("近 30 天總量", vs ? "比前 30 天 " + vs : "不含快取拆分（OpenAI 統計）", fmt(last30), undefined, { valueColor: new Color(CODEX) });
    metricRow("最新一天（" + md(lastD) + "）", "OpenAI 每日統計約延遲 1–2 天（UTC）", fmt(lastT), undefined);
    const life = cx.lifetime != null ? fmt(cx.lifetime) : "–";
    const peak = cx.peak != null ? fmt(cx.peak) : "–";
    const streak = cx.streak != null ? cx.streak + " 天" : "–";
    const best = cx.best_streak != null ? cx.best_streak + " 天" : "–";
    metricRow("累計與紀錄", "單日最高 " + peak + "・連用 " + streak + "（最長 " + best + "）", life, cx.lifetime != null ? "全帳號統計" : undefined);
    header("近 7 天每日用量");
    cx.daily.slice(-7).reverse().forEach(([day, tok]) => metricRow(day, day === data.range?.[1] ? "今天" : undefined, fmt(tok), undefined));
    const months = {};
    cx.daily.forEach(([day, tok]) => {
      const ym = String(day).slice(0, 7);
      if (!months[ym]) months[ym] = { tok: 0, days: 0 };
      months[ym].tok += tok;
      if (tok > 0) months[ym].days++;
    });
    const mKeys = Object.keys(months).sort().slice(-6).reverse();
    if (mKeys.length) {
      header("近 6 個月用量彙整");
      mKeys.forEach(ym => metricRow(ym, months[ym].days + " 天有紀錄", fmt(months[ym].tok), undefined));
    }
  };
  const renderAntigravity = () => {
    if (!data) return action("暫時讀不到用量資料", "iCloud 可能還在同步，請回總覽重新讀取。", () => { view = "overview"; });
    const agyPools = (data.others || []).filter(o => o.name === "Antigravity");
    if (agyPools.length) {
      agyPools.forEach(pool => renderLimitSection("Antigravity 方案額度" + (pool.models ? "・" + pool.models : ""), pool.limits || [], "這次沒讀到額度", data));
    } else {
      renderLimitSection("Antigravity 方案額度", [], "這台 Mac 沒找到 agy CLI", data);
    }
    const ax = data.antigravity;
    if (!ax || !ax.daily || !ax.daily.length) {
      header("近 30 天 Token 明細（本機 agy CLI）");
      return action(ax ? "還沒有 Antigravity 用量" : "沒找到 Antigravity", ax ? "這台 Mac 還沒有可統計的本機對話紀錄。" : "裝好 agy CLI 並使用後就會出現。", () => {});
    }
    header("近 30 天 Token 明細（本機 agy CLI）");
    renderSplitRows(ax.last30, ax.today, ax.prev30, ax.lifetime, ax.peak, ax.streak, ax.best_streak, true,
      ledgerLifetimeSub(ax.active_days, ax.since, ax.daily, data.range?.[1]));
    if ((ax.models || []).length) {
      header("近 30 天各模型 Token 排行");
      const sumTok = ax.last30?.total || ax.models.reduce((s, x) => s + x[1], 0);
      ax.models.forEach(([m, tok]) => {
        const share = sumTok > 0 ? Math.round(tok / sumTok * 1000) / 10 : 0;
        metricRow(modelName(m), m + "・占比 " + share + "%", fmt(tok), undefined);
      });
    }
    renderCostSections(ax.costs, ax.cost_usd || 0, ax.cost_nocache_usd || 0, SETTINGS.agyPlanUSD || 20, new Color(ANTIGRAVITY));
  };
  const renderSettings = () => {
    header("預覽（點小／中／大）");
    PAGES.forEach(([name, page]) => sizeRow(name, page));
    lockRow("鎖定畫面・長方形", "accessoryRectangular");
    lockRow("鎖定畫面・圓形", "accessoryCircular");
    header("通知");
    toggle("notifyReset", "額度重置時通知", "各家 5 小時與每週額度回滿的那一刻（事先排好，時間準）");
    toggle("notifyHigh", "5 小時額度用到 " + SETTINGS.highAt + "% 時通知", "各家每個 5 小時區段最多一次");
    toggle("notifyWeeklyHigh", "每週額度用到 " + SETTINGS.highAt + "% 時通知", "各家每週最多一次，附重置時間與耗盡推估");
    action("　門檻：" + SETTINGS.highAt + "%（點一下切換 70／80／90）", null, () => {
      SETTINGS.highAt = SETTINGS.highAt >= 90 ? 70 : SETTINGS.highAt + 10; save(); });
    // iOS usually shows no banner for an app that is open in front, so the test fires 5 s later:
    // schedule it, then go to the Home Screen or lock the phone.
    action("送一則測試通知（5 秒後）", "按下後回到主畫面或鎖定螢幕", async () => {
      try {
        await notify("ai-test", "AI 用量小工具", "通知正常運作。", { at: new Date(Date.now() + 5000) });
        await info("已排定測試通知", "5 秒後送出。請現在回到主畫面或鎖定螢幕；App 開在前景時 iOS 通常不會跳出橫幅。");
      } catch (e) { await info("排定失敗", String(e)); }
    });
    action("查看已排定與已送出的通知", "確認通知有沒有排上", async () => {
      try {
        const pending = await Notification.allPending(), delivered = await Notification.allDelivered();
        const line = n => "・" + n.title + (n.nextTriggerDate ? "（" + shortTime(n.nextTriggerDate.toISOString()) + "）" : "");
        await info("通知", "已排定 " + pending.length + " 則\n" + pending.map(line).join("\n") +
          "\n\n通知中心裡還有 " + delivered.length + " 則\n" + delivered.slice(0, 5).map(line).join("\n"));
      } catch (e) { await info("讀取失敗", String(e)); }
    });
    header("外觀");
    toggle("transparent", "透明背景", "顯示桌布（iOS 27.2 以上才有效）");
    toggle("refreshButton", "點標題列重新整理 ↻", "點小工具最上面那一列就地重畫，不必打開 Scriptable（iOS 17 以上）");
    action("主題：" + ({ default: "預設", warm: "暖橘漸層", night: "夜空" }[SETTINGS.theme] || "預設") + "（點一下切換）", null, () => {
      const order = ["default", "warm", "night"]; SETTINGS.theme = order[(order.indexOf(SETTINGS.theme) + 1) % order.length]; save(); });
    action("Claude 費用頁方案：$" + SETTINGS.planUSD + "／月（點一下切換 20／100／200）", "Pro $20、Max $100、Max $200", () => {
      const order = [20, 100, 200]; SETTINGS.planUSD = order[(order.indexOf(SETTINGS.planUSD) + 1) % order.length]; save(); });
    action("Antigravity 費用頁方案：$" + SETTINGS.agyPlanUSD + "／月（點一下切換 20／250）", "Google AI Pro $20、AI Ultra $250", () => {
      const order = [20, 250]; SETTINGS.agyPlanUSD = order[(order.indexOf(SETTINGS.agyPlanUSD) + 1) % order.length]; save(); });
    header("提醒事項與行事曆");
    toggle("weeklyReminder", "每週額度用到 " + SETTINGS.highAt + "% 時建提醒事項", "第一次會詢問提醒事項權限");
    toggle("calendarReset", "把每週額度重置時間寫進行事曆", "第一次會詢問行事曆權限");
    header("版本");
    toggle("checkUpdates", "自動檢查新版", "每 12 小時讀一次 GitHub 上的版本號，不傳出任何資料");
    action("目前 " + VERSION + (MEMO.latest ? "・GitHub 最新 " + MEMO.latest : ""), "點一下立刻檢查", async () => {
      const res = await checkUpdate();
      writeMemo();
      if (!res.ok) await info("檢查失敗", res.err);
      else if (hasUpdate()) await info("發現新版 " + MEMO.latest, "點下方「更新到 " + MEMO.latest + "」即可下載新版。");
      else await info("已是最新版", "目前使用的 " + VERSION + " 已是最新版本。");
    });
    if (hasUpdate()) action("更新到 " + MEMO.latest, "從 GitHub 下載新版取代這個腳本，完成後重新執行", async () => {
      try {
        const { isCopy } = await selfUpdate();
        await info("已更新", isCopy
          ? "已更新主腳本「AI Token 用量」，請改由主腳本執行；其他頁面會在下次匯出時自動同步。"
          : "請關掉後重新執行腳本。");
      } catch (e) { await info("更新失敗", String(e)); } }, true);
  };
  function render() {
    t.removeAllRows();
    addNavRow();
    if (view !== "settings" && hasUpdate()) {
      action("⬇ 有新版 " + MEMO.latest, "目前 " + VERSION + "・點此前往設定頁更新", () => { view = "settings"; });
    }
    if (view === "claude") renderClaude();
    else if (view === "codex") renderCodex();
    else if (view === "antigravity") renderAntigravity();
    else if (view === "settings") renderSettings();
    else renderOverview();
    t.reload();
  }
  render();
  await t.present(true);
}

// ---------- 主程式 ----------
const PAGES = [["各家", othersPage], ["Claude", usagePage], ["Claude 額度", limitsPage], ["Claude 費用", costPage], ["Codex", codexPage],
  ["Codex 額度", codexLimitsPage], ["Antigravity", antigravityPage], ["Antigravity 額度", antigravityLimitsPage], ["Antigravity 費用", antigravityCostPage]];
// Page copies made by the Mac are named "AI Token 用量・<頁名>", so they pick their page from their own name
// and the Parameter field can stay empty. A typed Parameter still wins.
const MAIN_SCRIPT = "AI Token 用量";
function pageFromName() {
  const n = String(Script.name() || "");
  const i = n.lastIndexOf("・");
  return i >= 0 ? n.slice(i + 1) : "";
}
// The specific pages come first, so "Claude 額度" is the limits page and only a bare "Claude" is the usage page.
// Nothing at all (the main script, "AI Token 用量") is every provider's limits. Old Parameters (額度, 各家, 用量…) still work.
function pickPage(param) {
  const p = String(param || "").replace(/\s+/g, "").toLowerCase();
  if (p.includes("尺規") || p.includes("ruler")) return rulerPage;
  const isAgy = p.includes("antigravity") || p.includes("agy"), isCodex = p.includes("codex"),
    isLimit = p.includes("額度") || p.includes("limit"), isCost = p.includes("費用") || p.includes("cost");
  if (isAgy && isCost) return antigravityCostPage;
  if (isCodex && isCost) return codexPage;
  if (isCost) return costPage;
  if (isAgy && isLimit) return antigravityLimitsPage;
  if (isCodex && isLimit) return codexLimitsPage;
  if (isAgy) return antigravityPage;
  if (isCodex) return codexPage;
  if (["各家", "chatgpt", "gemini"].some(k => p.includes(k))) return othersPage;
  if (isLimit) return limitsPage;
  if (["claude", "用量", "usage"].some(k => p.includes(k))) return usagePage;
  return othersPage;
}
function newWidget() {
  const w = new ListWidget();
  w.setPadding(12, 14, 12, 14);
  w.refreshAfterDate = nextRefresh(null);
  return w;
}

// iCloud may hand back nothing while the Mac is rewriting the file or the copy is not downloaded yet,
// so fall back to the last good copy kept on the phone.
async function loadData() {
  const local = FileManager.local();
  const cache = local.joinPath(local.cacheDirectory(), "ai-usage-last-good.json");
  try {
    if (fm.fileExists(path)) {
      await fm.downloadFileFromiCloud(path);
      const d = JSON.parse(fm.readString(path) || "null");
      if (d && d.last30 && d.daily) {
        local.writeString(cache, JSON.stringify(d));
        return d;
      }
    }
  } catch (e) {
    console.log("讀取 ai-usage.json 失敗：" + e);
  }
  if (local.fileExists(cache)) {
    try { return JSON.parse(local.readString(cache)); } catch (e) {}
  }
  return null;
}

// Ask iOS to refresh in 5 minutes, or 30 s after the next limit resets if that comes sooner,
// so a reset shows up as 0% without waiting. iOS treats this as a hint and may come later.
// If the copy iCloud handed us is already old (the phone had not downloaded the Mac's newer file yet),
// the download has just been requested, so ask iOS to come back in 2 minutes instead of 5.
function nextRefresh(data) {
  const stale = data && data.generated && Date.now() - new Date(data.generated).getTime() > 10 * 60 * 1000;
  let t = Date.now() + (stale ? 2 : 5) * 60 * 1000;
  ((data && data.limits) || []).concat(...((data && data.others) || []).map(o => o.limits || [])).forEach(x => {
    const r = x.resets ? new Date(x.resets).getTime() + 30000 : 0;
    if (r > Date.now() && r < t) t = r;
  });
  return new Date(t);
}

function build(page, data, family) {
  // iPad extra large sizes (9): use the roomy large layout; it sits centred in the wider widget.
  if (family === "extraLarge" || family === "extraLargePortrait") family = "large";
  BIG = family === "large";
  SMALL = family === "small";
  const w = newWidget();
  if (!String(family).startsWith("accessory")) {  // the lock screen keeps the system's own background
    if (!applyTheme(w)) w.backgroundColor = C.bg;  // a gradient theme sets its own background
  }
  w.refreshAfterDate = nextRefresh(data);
  if (!data) {
    notice(w, null, "AI 用量", C.actual, "暫時讀不到用量資料",
      "iCloud 可能還在同步，稍後會自動重試；也可以點一下小工具重新執行。", 3);
  } else if (String(family).startsWith("accessory")) {
    lockPage(w, data, family, pageProvider(page));  // lock screen: adapts to the chosen provider or shows all
  } else {
    page(w, data, family);
    if (hasUpdate() && family !== "small") {
      w.addSpacer(2);
      const u = w.addStack();
      u.addSpacer();
      sym(u, "arrow.down.circle.fill", 9, C.cache, "↓");
      u.addSpacer(3);
      label(u, "有新版 " + MEMO.latest + "，在 Scriptable 執行腳本即可更新", 8, C.cache);
    }
  }
  return w;
}

const data = await loadData();
if (config.runsInWidget) {
  Script.setWidget(build(pickPage(args.widgetParameter || pageFromName()), data, config.widgetFamily || "large"));
  try { await sideEffects(data); } catch (e) { console.log(e); }
} else if (!config.runsInApp) {
  // Run from Shortcuts or Siri: no menu; loading the data above already refreshed the phone's cached copy.
  // Hand back a sentence Siri can read out.
  const sProvider = pageProvider(pickPage((typeof args !== "undefined" && (args.shortcutParameter || args.widgetParameter)) || pageFromName()));
  const speech = spokenSummary(data, sProvider);
  Script.setShortcutOutput(speech);
  if (config.runsWithSiri) Speech.speak(speech);  // (4) Siri reads it out, no extra Shortcuts action needed
  try { await sideEffects(data); } catch (e) { console.log(e); }
} else {
  // Run inside the app: multi-provider overview, details, previews, and settings.
  try { await sideEffects(data); } catch (e) { console.log(e); }
  await appPage(data);
}
Script.complete();
