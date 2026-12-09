import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "..");
const WIDGET_SRC = fs.readFileSync(path.join(ROOT, "ios", "AI Token 用量.js"), "utf8");
const SAMPLE = JSON.parse(fs.readFileSync(path.join(ROOT, "tools", "preview", "sample.json"), "utf8"));

function clone(v) {
  return v === undefined ? undefined : JSON.parse(JSON.stringify(v));
}

async function runWidget(opts = {}) {
  const nowMs = opts.nowMs ?? Date.parse("2026-11-27T01:25:00+08:00");
  const files = new Map();
  if (opts.data !== undefined && opts.data !== null) {
    files.set("/icloud/ai-usage.json", JSON.stringify(opts.data));
  }
  if (opts.settings) {
    files.set("/icloud/ai-usage-settings.json", JSON.stringify(opts.settings));
  }
  if (opts.memo) {
    files.set("/icloud/ai-usage-state.json", JSON.stringify(opts.memo));
  }

  const events = {
    widget: null,
    presented: [],
    shortcutOutput: null,
    spoken: [],
    notifications: [],
    removedPending: [],
    reminders: [],
    calendarEvents: [],
    downloaded: [],
    alerts: [],
    completed: false,
  };

  class FakeDate extends Date {
    constructor(...args) {
      if (args.length === 0) super(nowMs);
      else super(...args);
    }
    static now() { return nowMs; }
    static parse(s) { return Date.parse(s); }
    static UTC(...a) { return Date.UTC(...a); }
  }

  class Color {
    constructor(hex, alpha = 1) { this.hex = hex; this.alpha = alpha; }
    static dynamic(light, dark) { return { dynamic: true, light, dark, hex: light.hex, alpha: light.alpha }; }
    static white() { return new Color("#ffffff"); }
    static gray() { return new Color("#8e8e93"); }
    static black() { return new Color("#000000"); }
  }
  const Font = {
    systemFont: s => ({ s, w: 400 }),
    boldSystemFont: s => ({ s, w: 700 }),
    boldRoundedSystemFont: s => ({ s, w: 700, r: true }),
  };
  class Size { constructor(width, height) { this.width = width; this.height = height; } }
  class Point { constructor(x, y) { this.x = x; this.y = y; } }
  class Rect { constructor(x, y, width, height) { Object.assign(this, { x, y, width, height }); } }
  class Path {
    move() {} addLine() {} addRoundedRect() {} closeSubpath() {}
  }
  class DrawContext {
    constructor() { this.texts = []; this.size = new Size(0, 0); }
    setFillColor() {} setStrokeColor() {} setLineWidth() {}
    fillRect() {} addPath() {} fillPath() {} strokePath() {}
    setFont() {} setTextColor() {}
    setTextAlignedLeft() {} setTextAlignedCenter() {} setTextAlignedRight() {}
    drawText(t) { this.texts.push(String(t)); }
    drawTextInRect(t) { this.texts.push(String(t)); }
    getImage() { return { size: this.size, texts: this.texts }; }
  }
  class WText {
    constructor(text) { this.text = String(text); }
  }
  class WDate {
    constructor(date) { this.date = date; this.style = "relative"; }
    applyRelativeStyle() { this.style = "relative"; }
    applyTimerStyle() { this.style = "timer"; }
    rightAlignText() {}
  }
  class WImage {
    constructor(image) { this.image = image; }
    leftAlignImage() {}
  }
  class WStack {
    constructor() { this.items = []; }
    addStack() { const s = new WStack(); this.items.push(s); return s; }
    addText(t) { const x = new WText(t); this.items.push(x); return x; }
    addDate(d) { const x = new WDate(d); this.items.push(x); return x; }
    addImage(i) { const x = new WImage(i); this.items.push(x); return x; }
    addSpacer(n) { this.items.push({ spacer: n ?? null }); return {}; }
    layoutVertically() {} layoutHorizontally() {}
    centerAlignContent() {} setAction() {}
    setPadding() {}
  }
  class ListWidget extends WStack {
    presentSmall() { events.presented.push({ family: "small", widget: this }); return Promise.resolve(); }
    presentMedium() { events.presented.push({ family: "medium", widget: this }); return Promise.resolve(); }
    presentLarge() { events.presented.push({ family: "large", widget: this }); return Promise.resolve(); }
    presentAccessoryCircular() { events.presented.push({ family: "accessoryCircular", widget: this }); return Promise.resolve(); }
    presentAccessoryRectangular() { events.presented.push({ family: "accessoryRectangular", widget: this }); return Promise.resolve(); }
  }
  class DateFormatter {
    string(d) {
      const p = n => String(n).padStart(2, "0");
      return (this.dateFormat || "")
        .replace("M/d", (d.getMonth() + 1) + "/" + d.getDate())
        .replace("HH", p(d.getHours()))
        .replace("mm", p(d.getMinutes()));
    }
  }
  class SFSymbol {
    static named(n) { const s = new SFSymbol(); s.name = n; s.image = { size: new Size(14, 14), texts: [] }; return s; }
    applyFont() {}
  }
  class LinearGradient { constructor() { this.colors = []; this.locations = []; } }
  class Notification {
    setTriggerDate(d) { this.nextTriggerDate = d; }
    schedule() { events.notifications.push(this); return Promise.resolve(); }
    static removePending(ids) { events.removedPending.push(...ids); return Promise.resolve(); }
    static allPending() { return Promise.resolve([]); }
    static allDelivered() { return Promise.resolve([]); }
  }
  class Reminder {
    save() { events.reminders.push(this); }
  }
  class CalendarEvent {
    save() { events.calendarEvents.push(this); }
  }
  const Calendar = {
    defaultForReminders: () => Promise.resolve({ id: "rem" }),
    defaultForEvents: () => Promise.resolve({ id: "cal" }),
  };
  class Request {
    constructor(url) { this.url = url; }
    loadString() {
      if (opts.requestLoadString) return opts.requestLoadString(this.url);
      return Promise.reject(new Error("offline test"));
    }
  }
  class UITableRow {
    constructor() { this.cells = []; }
    addText(title, sub) { const c = { kind: "text", title, sub, leftAligned() {}, rightAligned() {}, centerAligned() {} }; this.cells.push(c); return c; }
    addButton(title) { const c = { kind: "button", title, leftAligned() {}, rightAligned() {}, centerAligned() {} }; this.cells.push(c); return c; }
  }
  class UITable {
    constructor() { this.rows = []; }
    removeAllRows() { this.rows = []; }
    addRow(r) { this.rows.push(r); }
    reload() {}
    async present() {
      if (opts.onSettingsTable) await opts.onSettingsTable(this);
    }
  }
  class Alert {
    addAction() {}
    present() {
      events.alerts.push({ title: this.title, message: this.message });
      return Promise.resolve();
    }
  }

  const makeFM = base => ({
    documentsDirectory: () => base,
    cacheDirectory: () => base,
    joinPath: (a, b) => a + "/" + b,
    fileExists: p => opts.fileExists ? opts.fileExists(p, files) : files.has(p),
    downloadFileFromiCloud: async p => {
      events.downloaded.push(p);
      if (opts.onDownload) await opts.onDownload(p, files);
    },
    readString: p => files.get(p) ?? null,
    writeString: (p, v) => { files.set(p, String(v)); },
    fileName: p => path.basename(p),
  });

  const ctx = {
    Date: FakeDate,
    Color, Font, Size, Point, Rect, Path, DrawContext, ListWidget, DateFormatter, SFSymbol, LinearGradient,
    Notification, Reminder, CalendarEvent, Calendar, Request, UITable, UITableRow, Alert,
    FileManager: { iCloud: () => makeFM("/icloud"), local: () => makeFM("/local") },
    Device: { screenSize: () => new Size(402, 874), isPad: () => false, isPhone: () => true },
    Script: {
      name: () => opts.scriptName ?? "AI Token 用量",
      setWidget: w => { events.widget = w; },
      setShortcutOutput: s => { events.shortcutOutput = s; },
      complete: () => { events.completed = true; },
    },
    Speech: { speak: s => { events.spoken.push(s); } },
    config: {
      runsInWidget: opts.runsInWidget ?? true,
      runsInApp: opts.runsInApp ?? false,
      runsWithSiri: opts.runsWithSiri ?? false,
      widgetFamily: opts.widgetFamily ?? "large",
    },
    args: {
      widgetParameter: opts.widgetParameter ?? "",
      shortcutParameter: opts.shortcutParameter ?? "",
    },
    module: { filename: opts.filename ?? "/icloud/AI Token 用量.js" },
    console: { log: () => {} },
  };

  vm.runInNewContext(`(async () => {\n${WIDGET_SRC}\n})()`, ctx);
  // Wait for async IIFE microtasks to drain.
  for (let i = 0; i < 40 && !events.completed; i++) {
    await new Promise(r => setTimeout(r, 5));
  }
  assert.equal(events.completed, true, "script did not call Script.complete()");
  return {
    events,
    files,
    memo: files.has("/icloud/ai-usage-state.json") ? JSON.parse(files.get("/icloud/ai-usage-state.json")) : {},
    settings: files.has("/icloud/ai-usage-settings.json") ? JSON.parse(files.get("/icloud/ai-usage-settings.json")) : {},
  };
}

function collectTexts(node, out = []) {
  if (!node) return out;
  if (typeof node.text === "string") out.push(node.text);
  if (node.image && Array.isArray(node.image.texts)) out.push(...node.image.texts);
  if (Array.isArray(node.items)) node.items.forEach(x => collectTexts(x, out));
  return out;
}

const tests = [];
const test = (name, fn) => tests.push({ name, fn });

test("page routing via Script.name, legacy Parameter, and Parameter precedence", async () => {
  const cases = [
    ["AI Token 用量", "", "各家方案額度"],
    ["AI Token 用量・Claude", "", "Claude 用量"],
    ["AI Token 用量・Claude 額度", "", "Claude 方案額度"],
    ["AI Token 用量・Claude 費用", "", "Claude 費用（API 估價）"],
    ["AI Token 用量・Codex", "", "Codex 用量"],
    ["AI Token 用量・Codex 額度", "", "Codex 方案額度・Plus"],
    ["AI Token 用量・Antigravity", "", "Antigravity 用量"],
    ["AI Token 用量・Antigravity 額度", "", "Antigravity 方案額度"],
    ["AI Token 用量・Antigravity 費用", "", "Antigravity 費用（API 估價）"],
    ["AI Token 用量", "額度", "Claude 方案額度"],
    ["AI Token 用量", "usage", "Claude 用量"],
    ["AI Token 用量", "各家", "各家方案額度"],
    ["AI Token 用量・Claude", "Codex", "Codex 用量"], // Parameter overrides script name
    ["AI Token 用量", "尺規", "螢幕 402×874・large"],
  ];
  for (const [scriptName, widgetParameter, expected] of cases) {
    const { events } = await runWidget({ data: SAMPLE, scriptName, widgetParameter, widgetFamily: "large" });
    const texts = collectTexts(events.widget);
    assert.ok(texts.some(t => t.includes(expected)), `${scriptName}/${widgetParameter}: expected ${expected}, got ${texts.join(" | ")}`);
  }
});

test("all 9 pages render in small/medium/large without error", async () => {
  const scripts = [
    "AI Token 用量", "AI Token 用量・Claude", "AI Token 用量・Claude 額度", "AI Token 用量・Claude 費用",
    "AI Token 用量・Codex", "AI Token 用量・Codex 額度", "AI Token 用量・Antigravity",
    "AI Token 用量・Antigravity 額度", "AI Token 用量・Antigravity 費用",
  ];
  for (const scriptName of scripts) {
    for (const widgetFamily of ["small", "medium", "large"]) {
      const { events } = await runWidget({ data: SAMPLE, scriptName, widgetFamily });
      assert.ok(events.widget, `missing widget for ${scriptName} ${widgetFamily}`);
      assert.ok(collectTexts(events.widget).length > 0, `empty texts for ${scriptName} ${widgetFamily}`);
    }
  }
});

test("missing, null, and legacy data degrade gracefully with clean agy copy", async () => {
  const { events: noData } = await runWidget({ data: null, scriptName: "AI Token 用量", widgetFamily: "medium" });
  assert.ok(collectTexts(noData.widget).includes("暫時讀不到用量資料"));

  const legacy = clone(SAMPLE);
  delete legacy.others;
  delete legacy.codex;
  delete legacy.antigravity;
  delete legacy.costs;
  for (const [scriptName, want] of [
    ["AI Token 用量", "這份資料還沒有這一頁"],
    ["AI Token 用量・Codex", "這份資料還沒有這一頁"],
    ["AI Token 用量・Antigravity", "這份資料還沒有這一頁"],
    ["AI Token 用量・Claude 費用", "這份資料還沒有這一頁"],
  ]) {
    const { events } = await runWidget({ data: legacy, scriptName, widgetFamily: "medium" });
    assert.ok(collectTexts(events.widget).includes(want), `${scriptName} missing old-data msg`);
  }

  const noAgy = clone(SAMPLE);
  noAgy.antigravity = null;
  for (const scriptName of ["AI Token 用量・Antigravity", "AI Token 用量・Antigravity 費用"]) {
    const { events } = await runWidget({ data: noAgy, scriptName, widgetFamily: "medium" });
    const joined = collectTexts(events.widget).join(" ");
    assert.ok(joined.includes("agy CLI"), `${scriptName}: expected agy CLI msg, got ${joined}`);
    assert.ok(!joined.includes("CLI 或 App"), `${scriptName}: stale copy remained`);
  }
});

test("applyTheme resets palette across repeated previews in one settings session", async () => {
  await runWidget({
    data: SAMPLE,
    runsInWidget: false,
    runsInApp: true,
    settings: { theme: "night", transparent: false, checkUpdates: false },
    onSettingsTable: async t => {
      const switchTab = async lbl => {
        const b = t.rows[0].cells.find(c => c.kind === "button" && c.title.replace(/^● /, "") === lbl);
        assert.ok(b, `missing nav button ${lbl}`);
        await b.onTap();
      };
      await switchTab("設定");
      const findThemeBtn = () => t.rows.find(r => r.cells[0]?.title?.startsWith("主題："));
      const findTransBtn = () => t.rows.find(r => r.cells[0]?.title === "☐  透明背景" || r.cells[0]?.title === "☑︎  透明背景");
      const tapPreview = async () => {
        const row = t.rows.find(r => r.cells[0]?.title === "各家");
        assert.ok(row, "missing 各家 preview row");
        await row.cells[2].onTap(); // 各家 -> medium
      };

      // 1. Night theme
      await tapPreview();
      // 2. Switch night -> default
      await findThemeBtn().onSelect();
      await tapPreview();
      // 3. Switch default -> warm
      await findThemeBtn().onSelect();
      await tapPreview();
      // 4. Switch warm -> night -> default, toggle transparent on, preview, toggle off, preview
      await findThemeBtn().onSelect();
      await findThemeBtn().onSelect();
      await findTransBtn().onSelect();
      await tapPreview();
      await findTransBtn().onSelect();
      await tapPreview();
    },
  }).then(({ events }) => {
    assert.equal(events.presented.length, 5);
    const [nightW, defaultW, warmW, transW, cleanDefaultW] = events.presented.map(p => p.widget);
    assert.equal(nightW.backgroundGradient.colors[0].hex, "#232c57");
    assert.equal(defaultW.backgroundGradient, undefined);
    assert.equal(defaultW.backgroundColor.light.hex, "#faf9f5");
    assert.equal(defaultW.items[0].items[2].textColor.light.hex, "#1f1e1d");
    assert.equal(warmW.backgroundGradient.colors[0].light.hex, "#f7cdb4");
    assert.equal(transW.backgroundStyle, "transparent");
    assert.equal(cleanDefaultW.backgroundStyle, undefined);
    assert.equal(cleanDefaultW.backgroundColor.light.hex, "#faf9f5");
  });
});

test("negative cache savings clamp to $0", async () => {
  const d = clone(SAMPLE);
  d.cost_usd = 150;
  d.cost_nocache_usd = 100;
  const { events } = await runWidget({ data: d, scriptName: "AI Token 用量・Claude 費用", widgetFamily: "medium" });
  const texts = collectTexts(events.widget);
  assert.ok(texts.includes("$0"), `expected clamped $0, got ${texts.join(" | ")}`);
  assert.ok(!texts.some(t => t.includes("$-")), `found negative dollar: ${texts.join(" | ")}`);
});

test("multi-provider Lock Screen renders各家, Claude, Codex, Antigravity and Claude-only fallback", async () => {
  for (const widgetFamily of ["accessoryInline", "accessoryCircular", "accessoryRectangular"]) {
    const { events: allEv } = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量", widgetFamily });
    const allTexts = collectTexts(allEv.widget).join(" ");
    if (widgetFamily === "accessoryInline") {
      assert.ok(allTexts.includes("Claude 42%") && allTexts.includes("Codex 23%") && allTexts.includes("Agy 35%"), allTexts);
    } else if (widgetFamily === "accessoryCircular") {
      assert.ok(allTexts.includes("42%") && allTexts.includes("Claude"), allTexts);
    } else {
      assert.ok(allTexts.includes("✻ AI 額度") && allTexts.includes("Codex") && allTexts.includes("Gemini"), allTexts);
    }

    const { events: codexEv } = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量・Codex", widgetFamily });
    assert.ok(collectTexts(codexEv.widget).join(" ").includes("Codex"));

    const { events: agyEv } = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量・Antigravity", widgetFamily });
    assert.ok(collectTexts(agyEv.widget).join(" ").includes("Gemini") || collectTexts(agyEv.widget).join(" ").includes("Agy"));
  }

  // Claude-only user keeps single-provider Claude lock screen on main script.
  const claudeOnly = clone(SAMPLE);
  claudeOnly.others = [];
  const { events: rectEv } = await runWidget({ data: claudeOnly, scriptName: "AI Token 用量", widgetFamily: "accessoryRectangular" });
  const rectTexts = collectTexts(rectEv.widget).join(" ");
  assert.ok(rectTexts.includes("✻ Claude") && !rectTexts.includes("✻ AI 額度"), rectTexts);
});

test("spokenSummary supports all-provider, single-provider, and Claude-only Macs", async () => {
  const { events: allEv } = await runWidget({ data: SAMPLE, runsInWidget: false, runsInApp: false, runsWithSiri: true });
  assert.ok(allEv.shortcutOutput.startsWith("AI 狀態："));
  assert.ok(allEv.shortcutOutput.includes("Claude") && allEv.shortcutOutput.includes("ChatGPT") && allEv.shortcutOutput.includes("Antigravity Gemini"));
  assert.ok(!allEv.shortcutOutput.includes("Claude/GPT"), "0% secondary pool should be omitted");
  assert.equal(allEv.spoken[0], allEv.shortcutOutput);

  const { events: codexEv } = await runWidget({
    data: SAMPLE, runsInWidget: false, runsInApp: false, shortcutParameter: "Codex",
  });
  assert.ok(codexEv.shortcutOutput.startsWith("Codex 狀態："));

  const { events: agyEv } = await runWidget({
    data: SAMPLE, runsInWidget: false, runsInApp: false, shortcutParameter: "Antigravity",
  });
  assert.ok(agyEv.shortcutOutput.startsWith("Antigravity 狀態："));

  const claudeOnly = clone(SAMPLE);
  claudeOnly.others = [];
  const { events: claudeEv } = await runWidget({ data: claudeOnly, runsInWidget: false, runsInApp: false });
  assert.ok(claudeEv.shortcutOutput.startsWith("Claude 狀態："));
});

test("sideEffects schedules resets, fires high-use notifications, and deduplicates across pools", async () => {
  const settings = {
    notifyReset: true,
    notifyHigh: true,
    highAt: 30,
    weeklyReminder: true,
    calendarReset: true,
    checkUpdates: false,
  };
  // Seed legacy MEMO.highFor so Claude 5h does NOT double-fire on upgrade.
  const first = await runWidget({
    data: SAMPLE,
    settings,
    memo: { highFor: SAMPLE.limits[0].resets },
  });
  const resetIds = first.events.notifications.filter(n => n.identifier.includes("-reset-")).map(n => n.identifier);
  assert.deepEqual(resetIds.sort(), [
    "antigravity-gemini-reset-5h",
    "antigravity-gemini-reset-week",
    "chatgpt-reset-5h",
    "chatgpt-reset-week",
    "claude-reset-5h",
    "claude-reset-week",
  ]);
  assert.ok(first.events.removedPending.includes("antigravity-claude-gpt-reset-5h"));

  const highIds = first.events.notifications.filter(n => n.identifier.endsWith("-high")).map(n => n.identifier);
  assert.deepEqual(highIds, ["antigravity-gemini-high"]);
  assert.equal(first.events.reminders.length, 2); // Claude 31% + ChatGPT 58%
  assert.equal(first.events.calendarEvents.length, 3); // Claude + ChatGPT + Antigravity Gemini

  // Second run with persisted memo deduplicates high-use, reminders, and calendar events.
  const second = await runWidget({ data: SAMPLE, settings, memo: first.memo });
  assert.equal(second.events.notifications.filter(n => n.identifier.endsWith("-high")).length, 0);
  assert.equal(second.events.reminders.length, 0);
  assert.equal(second.events.calendarEvents.length, 0);
});

test("nextRefresh picks soonest reset across Claude, ChatGPT, and Antigravity", async () => {
  const nowMs = Date.parse("2026-11-27T01:20:00+08:00");
  const d = clone(SAMPLE);
  d.generated = "2026-11-27T01:19:00+08:00";
  d.others[1].limits[0].resets = "2026-11-27T01:22:00+08:00"; // 2 min away (< 5m)
  const { events } = await runWidget({ data: d, nowMs });
  assert.equal(events.widget.refreshAfterDate.getTime(), Date.parse("2026-11-27T01:22:30+08:00"));

  d.generated = "2026-11-27T01:00:00+08:00"; // > 10m stale
  d.others[1].limits[0].resets = "2026-11-27T04:00:00+08:00";
  const { events: staleEv } = await runWidget({ data: d, nowMs });
  assert.equal(staleEv.widget.refreshAfterDate.getTime(), nowMs + 2 * 60 * 1000);
});

test("settingsPage renders all 9 page rows and 2 multi-provider Lock Screen rows", async () => {
  let table;
  await runWidget({
    data: SAMPLE,
    runsInWidget: false,
    runsInApp: true,
    settings: { checkUpdates: false },
    onSettingsTable: async t => {
      table = t;
      const settingsBtn = t.rows[0].cells.find(c => c.kind === "button" && c.title.replace(/^● /, "") === "設定");
      assert.ok(settingsBtn, "missing 設定 nav tab");
      await settingsBtn.onTap();
      // Tap each of the 4 Lock Screen rectangular buttons (各家, Claude, Codex, Agy).
      const lockRectRow = t.rows.find(r => r.cells[0]?.title === "鎖定畫面・長方形");
      assert.ok(lockRectRow, "missing lock rectangular row");
      assert.equal(lockRectRow.cells.filter(c => c.kind === "button").length, 4);
      for (const btn of lockRectRow.cells.filter(c => c.kind === "button")) {
        await btn.onTap();
      }
    },
  }).then(({ events }) => {
    assert.equal(events.presented.length, 4);
    assert.ok(table.rows.some(r => r.cells[0]?.title === "鎖定畫面・圓形"));
    assert.ok(table.rows.some(r => r.cells[0]?.title === "Antigravity 費用"));
  });
});

test("iCloud eviction downloads settings/state and never overwrites unreadable state or repeats side effects", async () => {
  const { events, files } = await runWidget({
    data: SAMPLE,
    settings: {
      notifyReset: true, notifyHigh: true, highAt: 30, weeklyReminder: true, calendarReset: true, checkUpdates: false,
    },
    fileExists: (p, map) => p === "/icloud/ai-usage-state.json" || map.has(p),
    onDownload: (p, map) => {
      if (p === "/icloud/ai-usage-state.json") map.delete(p); // readString returns null (evicted/failed)
    },
  });
  assert.ok(events.downloaded.includes("/icloud/ai-usage-settings.json"));
  assert.ok(events.downloaded.includes("/icloud/ai-usage-state.json"));
  assert.equal(files.has("/icloud/ai-usage-state.json"), false, "evicted state must not be overwritten with {}");
  assert.equal(events.notifications.length, 0, "must not fire notifications when state failed to load");
  assert.equal(events.reminders.length, 0, "must not create reminders when state failed to load");
  assert.equal(events.calendarEvents.length, 0, "must not create calendar events when state failed to load");
});

test("sideEffects prevents null-reset spam, skips past calendar events, and cancels orphaned resets", async () => {
  const settings = {
    notifyReset: true, notifyHigh: true, highAt: 70, weeklyReminder: true, calendarReset: true, checkUpdates: false,
  };
  const d = clone(SAMPLE);
  // Null reset with high % + past weekly reset
  d.limits[0].resets = null;
  d.limits[0].percent = 85;
  d.limits[0].at = "2026-11-27T01:20+08:00";
  d.limits[1].resets = "2026-11-26T23:00+08:00"; // expired
  d.limits[1].percent = 90;
  d.limits[1].at = "2026-11-27T01:20+08:00";
  d.others = [];

  const first = await runWidget({ data: d, settings });
  assert.equal(first.events.notifications.filter(n => n.identifier === "claude-high").length, 1);
  assert.equal(first.events.calendarEvents.length, 0, "past week.resets must not create past calendar event");

  // 5 minutes later: at advances on the same day, still must NOT double-notify.
  const d2 = clone(d);
  d2.limits[0].at = "2026-11-27T01:25+08:00";
  const second = await runWidget({ data: d2, settings, memo: first.memo, nowMs: Date.parse("2026-11-27T01:26:00+08:00") });
  assert.equal(second.events.notifications.filter(n => n.identifier === "claude-high").length, 0);

  // Orphaned reset IDs from a disappeared pool (or notifyReset toggled off) are removed.
  const prev = await runWidget({
    data: SAMPLE,
    settings: { notifyReset: true, notifyHigh: false, checkUpdates: false },
  });
  assert.ok(prev.memo.scheduledResets.includes("antigravity-gemini-reset-5h"));
  const noAgy = clone(SAMPLE);
  noAgy.others = [];
  const afterRemove = await runWidget({
    data: noAgy,
    settings: { notifyReset: false, notifyHigh: false, checkUpdates: false },
    memo: prev.memo,
  });
  assert.ok(afterRemove.events.removedPending.includes("antigravity-gemini-reset-5h"));
  assert.ok(afterRemove.events.removedPending.includes("claude-reset-5h"));
  assert.deepEqual(afterRemove.memo.scheduledResets, []);
});

test("night + transparent and warm + transparent omit backgroundGradient", async () => {
  for (const theme of ["night", "warm"]) {
    const { events } = await runWidget({
      data: SAMPLE,
      settings: { theme, transparent: true, checkUpdates: false },
      scriptName: "AI Token 用量",
      widgetFamily: "medium",
    });
    assert.equal(events.widget.backgroundStyle, "transparent", `${theme} + transparent`);
    assert.equal(events.widget.backgroundGradient, undefined, `${theme} + transparent gradient must be omitted`);
  }
});

test("reset formatting handles <30s, exact hours, expired subtitles, and pace anchoring", async () => {
  const nowMs = Date.parse("2026-11-27T01:25:00+08:00");
  const d = clone(SAMPLE);
  // 20 seconds left -> "不到 1 分", exact 2 hours -> "2 小時" (no "0 分"), expired -> no past "重置" subtitle,
  // 每週 Sonnet only pace supported on large limitsPage.
  d.limits = [
    { label: "5 小時", percent: 40, resets: "2026-11-27T01:25:20+08:00", at: "2026-11-27T01:24+08:00" },
    { label: "每週", percent: 25, resets: "2026-11-26T23:00+08:00", at: "2026-11-27T01:24+08:00" },
    { label: "每週 Sonnet only", percent: 20, resets: "2026-12-01T01:25+08:00", at: "2026-11-27T01:25+08:00" },
  ];
  const small = await runWidget({ data: d, scriptName: "AI Token 用量・Claude 額度", widgetFamily: "small", nowMs });
  const smallTexts = collectTexts(small.events.widget).join(" ");
  assert.ok(smallTexts.includes("5 小時：不到 1 分後重置"), smallTexts);
  assert.ok(smallTexts.includes("每週：已重置"), smallTexts);

  const large = await runWidget({ data: d, scriptName: "AI Token 用量・Claude 額度", widgetFamily: "large", nowMs });
  const largeTexts = collectTexts(large.events.widget).join(" ");
  assert.ok(largeTexts.includes("已重置"), largeTexts);
  assert.ok(!largeTexts.includes("23:00 重置"), "expired weekly reset must not show past HH:mm 重置");

  // Exact hour test in Siri
  d.limits[0].resets = "2026-11-27T03:25:00+08:00"; // 2h0m exact
  const siri = await runWidget({ data: d, runsInWidget: false, runsInApp: false, shortcutParameter: "Claude", nowMs });
  assert.ok(siri.events.shortcutOutput.includes("2 小時後重置"), siri.events.shortcutOutput);
  assert.ok(!siri.events.shortcutOutput.includes("0 分後重置"), siri.events.shortcutOutput);

  // Early weekly warmup (2h elapsed of 168h) suppresses noisy pace spike
  const dEarlyWeek = clone(SAMPLE);
  dEarlyWeek.limits = [
    { label: "5 小時", percent: 30, resets: "2026-11-27T05:25:00+08:00", at: "2026-11-27T01:25+08:00" },
    { label: "每週", percent: 2, resets: "2026-12-03T23:25:00+08:00", at: "2026-11-27T01:25+08:00" }, // 2h used of 168h (<3.36h)
  ];
  const early = await runWidget({ data: dEarlyWeek, scriptName: "AI Token 用量・Claude 額度", widgetFamily: "large", nowMs });
  const earlyTexts = collectTexts(early.events.widget).join(" ");
  assert.ok(!earlyTexts.includes("每週照這速度"), `early week pace should be suppressed: ${earlyTexts}`);
});

test("edge guards: empty Claude limits notice, Codex 費用 routing, empty daily/calendar, usd/modelName/priceErr, settings alerts", async () => {
  const emptyLimits = clone(SAMPLE);
  emptyLimits.limits = [];
  const limRes = await runWidget({ data: emptyLimits, scriptName: "AI Token 用量・Claude 額度", widgetFamily: "medium" });
  const limTexts = collectTexts(limRes.events.widget).join(" ");
  assert.ok(limTexts.includes("這次沒讀到 Claude 額度") && limTexts.includes("claude 登入"), limTexts);
  assert.ok(!limTexts.includes("早於這一頁上線"), limTexts);

  // "Codex 費用" routes cleanly to Codex usage, not Claude cost.
  const codexCost = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量", widgetParameter: "Codex 費用", widgetFamily: "medium" });
  assert.ok(collectTexts(codexCost.events.widget).some(t => t.includes("Codex 用量")));

  // Missing d.today in Claude Siri and empty daily/calendar do not throw.
  const sparse = clone(SAMPLE);
  delete sparse.today;
  sparse.daily = [];
  sparse.calendar = [];
  const siriMissingToday = await runWidget({ data: sparse, runsInWidget: false, runsInApp: false, shortcutParameter: "Claude" });
  assert.ok(siriMissingToday.events.shortcutOutput.startsWith("Claude 狀態："));
  const sparseWidget = await runWidget({ data: sparse, scriptName: "AI Token 用量・Claude", widgetFamily: "large" });
  assert.ok(sparseWidget.events.widget);

  // <$1 formatting, dated/bracket Claude & GPT model names, price error note
  const priced = clone(SAMPLE);
  priced.cost_usd = 0.42;
  priced.costs.daily[priced.costs.daily.length - 1][1] = 0.42;
  priced.costs.models = [["claude-3-5-sonnet-20241022", 0.42], ["gpt-5-codex", 12345]];
  priced.costs.prices = { source: "official", fetched: "2026-11-26T10:00:00+08:00", error: "curl timeout" };
  const costRes = await runWidget({ data: priced, scriptName: "AI Token 用量・Claude 費用", widgetFamily: "large" });
  const costTexts = collectTexts(costRes.events.widget).join(" ");
  assert.ok(costTexts.includes("<$1"), costTexts);
  assert.ok(costTexts.includes("Sonnet 3.5"), costTexts);
  assert.ok(costTexts.includes("GPT 5 Codex"), costTexts);
  assert.ok(costTexts.includes("更新失敗"), costTexts);

  // Manual update check alert feedback + selfUpdate from page copy guidance
  const { events: settingsEv } = await runWidget({
    data: SAMPLE,
    runsInWidget: false,
    runsInApp: true,
    filename: "/icloud/AI Token 用量・Claude.js",
    settings: { checkUpdates: true },
    requestLoadString: async url => {
      if (url.endsWith("/VERSION")) return "2099.1.1\n";
      return "Script.setWidget(); const VERSION = '2099.1.1';";
    },
    onSettingsTable: async t => {
      const settingsBtn = t.rows[0].cells.find(c => c.kind === "button" && c.title.replace(/^● /, "") === "設定");
      assert.ok(settingsBtn, "missing 設定 nav tab");
      await settingsBtn.onTap();
      const checkBtn = t.rows.find(r => r.cells[0]?.sub === "點一下立刻檢查");
      await checkBtn.onSelect();
      const updBtn = t.rows.find(r => r.cells[0]?.title?.startsWith("更新到 "));
      assert.ok(updBtn, "update row should appear after manual check");
      await updBtn.onSelect();
    },
  });
  assert.ok(settingsEv.alerts.some(a => a.title.includes("發現新版")), JSON.stringify(settingsEv.alerts));
  assert.ok(settingsEv.alerts.some(a => a.title === "已更新" && a.message.includes("主腳本「AI Token 用量」")), JSON.stringify(settingsEv.alerts));
});

test("poolRow right-aligns 5 小時 and 每週 window labels", async () => {
  const { events } = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量", widgetFamily: "large" });
  const labelBoxes = [];
  const walk = node => {
    if (!node || !Array.isArray(node.items)) return;
    const textItem = node.items.find(x => x && (x.text === "5 小時" || x.text === "每週"));
    if (textItem) labelBoxes.push({ text: textItem.text, items: node.items });
    node.items.forEach(walk);
  };
  walk(events.widget);
  assert.ok(labelBoxes.some(b => b.text === "5 小時"), "missing 5 小時 box");
  assert.ok(labelBoxes.some(b => b.text === "每週"), "missing 每週 box");
  for (const b of labelBoxes) {
    assert.deepEqual(b.items[0], { spacer: null }, `${b.text} label box must lead with flexible spacer`);
    assert.equal(b.items[1].text, b.text);
  }
});

test("per-provider cache staleness marks only stale pools while preserving fresh ones", async () => {
  const nowMs = Date.parse("2026-11-27T01:25:00+08:00");
  const d = clone(SAMPLE);
  d.generated = "2026-11-27T01:23:00+08:00"; // 2 min ago (file is fresh)
  d.limits.forEach(x => { x.at = "2026-11-27T01:23+08:00"; });
  d.others[0].limits.forEach(x => { x.at = "2026-11-27T00:58+08:00"; }); // 25 min older than generated -> 27 min total
  d.others[1].limits.forEach(x => { x.at = "2026-11-27T01:23+08:00"; });
  d.others[2].limits.forEach(x => { x.at = "2026-11-27T01:23+08:00"; });

  const codexMed = await runWidget({ data: d, scriptName: "AI Token 用量・Codex 額度", widgetFamily: "medium", nowMs });
  assert.ok(collectTexts(codexMed.events.widget).includes("快取 27 分前"));

  const codexSmall = await runWidget({ data: d, scriptName: "AI Token 用量・Codex 額度", widgetFamily: "small", nowMs });
  assert.ok(collectTexts(codexSmall.events.widget).includes("快取"));

  const claudeMed = await runWidget({ data: d, scriptName: "AI Token 用量・Claude 額度", widgetFamily: "medium", nowMs });
  const claudeTexts = collectTexts(claudeMed.events.widget);
  assert.ok(claudeTexts.includes("2 分鐘前"), claudeTexts);
  assert.ok(!claudeTexts.some(t => t.includes("快取")), claudeTexts);

  const plansLarge = await runWidget({ data: d, scriptName: "AI Token 用量", widgetFamily: "large", nowMs });
  const plansLargeTexts = collectTexts(plansLarge.events.widget);
  assert.ok(plansLargeTexts.some(t => t.includes("快取 27m") || t.includes("快取 27 分前")), plansLargeTexts);

  const plansMed = await runWidget({ data: d, scriptName: "AI Token 用量", widgetFamily: "medium", nowMs });
  assert.ok(collectTexts(plansMed.events.widget).includes("Plus・快取"));

  const plansSmall = await runWidget({ data: d, scriptName: "AI Token 用量", widgetFamily: "small", nowMs });
  assert.ok(collectTexts(plansSmall.events.widget).includes("舊"));
});

test("burn-rate depletion formatting and overrun warnings appear across 各家 and 額度 pages", async () => {
  const nowMs = Date.parse("2026-11-27T01:25:00+08:00");
  // ChatGPT weekly in SAMPLE projects 153% -> ~1天22小時用完
  const codexLarge = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量・Codex 額度", widgetFamily: "large", nowMs });
  assert.ok(collectTexts(codexLarge.events.widget).includes("約 1 天 22 小時用完"));

  const plansLarge = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量", widgetFamily: "large", nowMs });
  assert.ok(collectTexts(plansLarge.events.widget).includes("⚠ 週・約 1 天 22 小時用完"));

  const plansMed = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量", widgetFamily: "medium", nowMs });
  assert.ok(collectTexts(plansMed.events.widget).includes("↑"));

  const plansSmall = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量", widgetFamily: "small", nowMs });
  assert.ok(collectTexts(plansSmall.events.widget).includes("⚠ ChatGPT 週・約 1 天 22 小時用完"));

  // Check short depletion thresholds (<1m, <60m, 100%)
  const dShort = clone(SAMPLE);
  dShort.others = [];
  dShort.limits = [
    { label: "5 小時", percent: 99, resets: "2026-11-27T03:55:00+08:00", at: "2026-11-27T01:25:00+08:00" }, // left=2.5h, used=2.5h, deplete=2.5*1/99 h = 1.5m -> 約 2 分用完
    { label: "每週", percent: 100, resets: "2026-11-29T06:21:15+08:00", at: "2026-11-27T01:25:00+08:00" },
  ];
  const shortRes = await runWidget({ data: dShort, scriptName: "AI Token 用量・Claude 額度", widgetFamily: "large", nowMs });
  const shortTexts = collectTexts(shortRes.events.widget);
  assert.ok(shortTexts.includes("約 2 分用完"), shortTexts);
  assert.ok(shortTexts.includes("已達上限"), shortTexts);

  dShort.limits[0].percent = 99;
  dShort.limits[0].resets = "2026-11-27T05:55:00+08:00"; // used=0.5h, deplete in 0.5/99 h = 18s -> 即將用完
  const immedRes = await runWidget({ data: dShort, scriptName: "AI Token 用量・Claude 額度", widgetFamily: "large", nowMs });
  assert.ok(collectTexts(immedRes.events.widget).includes("即將用完"));
});

test("weekly high-use notifications fire once with depletion estimate and respect toggle", async () => {
  const settings = {
    notifyReset: false, notifyHigh: true, notifyWeeklyHigh: true, highAt: 30,
    weeklyReminder: false, calendarReset: false, checkUpdates: false,
  };
  const first = await runWidget({ data: SAMPLE, settings });
  const weeklyNotifs = first.events.notifications.filter(n => n.identifier.endsWith("-high-week"));
  assert.deepEqual(weeklyNotifs.map(n => n.identifier).sort(), ["chatgpt-high-week", "claude-high-week"]);
  const gptNotif = weeklyNotifs.find(n => n.identifier === "chatgpt-high-week");
  assert.ok(gptNotif.title.includes("每週額度用了 58%"), gptNotif.title);
  assert.ok(gptNotif.body.includes("照目前速度約 1 天 22 小時用完"), gptNotif.body);

  const second = await runWidget({ data: SAMPLE, settings, memo: first.memo });
  assert.equal(second.events.notifications.filter(n => n.identifier.endsWith("-high-week")).length, 0);

  const disabled = await runWidget({
    data: SAMPLE,
    settings: { ...settings, notifyWeeklyHigh: false },
  });
  assert.equal(disabled.events.notifications.filter(n => n.identifier.endsWith("-high-week")).length, 0);
});

test("appPage opens overview by default and drills down to Claude, Codex, and Antigravity details", async () => {
  const flatText = t => t.rows.flatMap(r => r.cells.flatMap(c => [c.title, c.sub].filter(Boolean))).join(" | ");
  await runWidget({
    data: SAMPLE,
    runsInWidget: false,
    runsInApp: true,
    memo: { latest: "2099.1.1", checkedAt: Date.parse("2026-11-27T01:25:00+08:00") },
    settings: { checkUpdates: true },
    onSettingsTable: async t => {
      const ov = flatText(t);
      assert.ok(ov.includes("● 總覽"), ov);
      assert.ok(ov.includes("⬇ 有新版 2099.1.1"), "missing update banner on overview");
      assert.ok(ov.includes("Claude") && ov.includes("ChatGPT Plus") && ov.includes("Antigravity・Gemini"), ov);
      assert.ok(ov.includes("近 30 天估價合計（Claude＋Antigravity）"), ov);
      assert.ok(ov.includes("$3,685"), "expected combined Claude ($3,436.5) + Agy ($248.59) total ~$3,685");

      // Tap Claude usage row -> switches to Claude detail tab
      const claudeRow = t.rows.find(r => r.cells[0]?.title === "Claude" && r.cells[1]?.sub?.includes("估"));
      assert.ok(claudeRow, "missing Claude overview row");
      await claudeRow.onSelect();
      const cl = flatText(t);
      assert.ok(cl.includes("● Claude"), cl);
      assert.ok(cl.includes("未快取輸入") && cl.includes("快取寫入") && cl.includes("45,897 則回覆"), cl);
      assert.ok(cl.includes("Haiku 5.5") && cl.includes("2026-09"), "expected top 4+ models and month history in app view");

      // Switch to Codex tab
      const codexTab = t.rows[0].cells.find(c => c.kind === "button" && c.title === "Codex");
      assert.ok(codexTab, "missing Codex nav button");
      await codexTab.onTap();
      const cx = flatText(t);
      assert.ok(cx.includes("● Codex"), cx);
      assert.ok(cx.includes("ChatGPT 方案額度・Plus") && cx.includes("近 7 天每日用量") && cx.includes("近 6 個月用量彙整"), cx);
      assert.ok(cx.includes("約 1 天 22 小時用完"), cx);

      // Switch to Antigravity tab
      const agyTab = t.rows[0].cells.find(c => c.kind === "button" && c.title === "Agy");
      assert.ok(agyTab, "missing Agy nav button");
      await agyTab.onTap();
      const ag = flatText(t);
      assert.ok(ag.includes("● Agy"), ag);
      assert.ok(ag.includes("近 30 天各模型 Token 排行") && ag.includes("gemini-4-neon-xhigh"), ag);
      assert.ok(ag.includes("4,844 則回覆") && ag.includes("Gemini 4 Neon"), ag);

      // Tapping update banner from detail view navigates to Settings
      const updBanner = t.rows.find(r => r.cells[0]?.title?.startsWith("⬇ 有新版"));
      assert.ok(updBanner, "missing update banner on detail view");
      await updBanner.onSelect();
      assert.ok(flatText(t).includes("● 設定"));
    },
  });
});

test("appPage opens page-specific script on matching provider tab, reloads iCloud, and handles null/Claude-only data", async () => {
  const flatText = t => t.rows.flatMap(r => r.cells.flatMap(c => [c.title, c.sub].filter(Boolean))).join(" | ");
  const refreshed = clone(SAMPLE);
  refreshed.today.total = 999999999;

  let readCount = 0;
  await runWidget({
    data: SAMPLE,
    runsInWidget: false,
    runsInApp: true,
    scriptName: "AI Token 用量・Antigravity 費用",
    settings: { checkUpdates: false },
    onDownload: (p, map) => {
      if (p === "/icloud/ai-usage.json") {
        readCount++;
        if (readCount >= 2) map.set(p, JSON.stringify(refreshed));
      }
    },
    onSettingsTable: async t => {
      assert.ok(flatText(t).includes("● Agy"), "Antigravity page script should open directly on Agy tab");
      const ovTab = t.rows[0].cells.find(c => c.kind === "button" && c.title === "總覽");
      await ovTab.onTap();
      const reloadRow = t.rows.find(r => r.cells[0]?.title === "重新讀取 iCloud 資料");
      assert.ok(reloadRow);
      await reloadRow.onSelect();
      assert.ok(flatText(t).includes("10.0億") || flatText(t).includes("今天 10.0億") || flatText(t).includes("9.9"), flatText(t));
    },
  });

  // Null data in App renders gracefully with reload and settings entry
  await runWidget({
    data: null,
    runsInWidget: false,
    runsInApp: true,
    settings: { checkUpdates: false },
    onSettingsTable: async t => {
      const txt = flatText(t);
      assert.ok(txt.includes("暫時讀不到用量資料") && txt.includes("重新讀取 iCloud 資料"), txt);
      assert.ok(!t.rows[0].cells.some(c => c.title?.includes("Codex") || c.title?.includes("Agy")), txt);
    },
  });

  // Claude-only Mac omits Codex/Agy nav tabs on overview
  const claudeOnly = clone(SAMPLE);
  claudeOnly.others = [];
  delete claudeOnly.codex;
  delete claudeOnly.antigravity;
  await runWidget({
    data: claudeOnly,
    runsInWidget: false,
    runsInApp: true,
    settings: { checkUpdates: false },
    onSettingsTable: async t => {
      const tabs = t.rows[0].cells.map(c => c.title);
      assert.deepEqual(tabs, ["● 總覽", "Claude", "設定"]);
    },
  });
});

test("lifetime scope subtitle, 半年紀錄 heatmap header, cross-year formatting, and legacy fallback", async () => {
  // Claude Large / Medium / Small
  const claudeLarge = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量・Claude", widgetFamily: "large" });
  const claudeLargeTexts = collectTexts(claudeLarge.events.widget);
  assert.ok(claudeLargeTexts.includes("54 天・8/28 起"), claudeLargeTexts.join(" | "));
  assert.ok(claudeLargeTexts.includes("半年紀錄"), claudeLargeTexts.join(" | "));
  assert.ok(claudeLargeTexts.includes("連用 27 天・最長 27 天"), claudeLargeTexts.join(" | "));
  assert.ok(!claudeLargeTexts.some(t => t.includes("連續")), claudeLargeTexts.join(" | "));

  const claudeMed = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量・Claude", widgetFamily: "medium" });
  assert.ok(collectTexts(claudeMed.events.widget).includes("54 天・8/28 起"));

  const claudeSmall = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量・Claude", widgetFamily: "small" });
  assert.ok(collectTexts(claudeSmall.events.widget).some(t => t.includes("連用 27 天")));

  // Antigravity & Codex
  const agyMed = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量・Antigravity", widgetFamily: "medium" });
  assert.ok(collectTexts(agyMed.events.widget).includes("53 天・9/27 起"));

  const codexLarge = await runWidget({ data: SAMPLE, scriptName: "AI Token 用量・Codex", widgetFamily: "large" });
  const codexTexts = collectTexts(codexLarge.events.widget);
  assert.ok(codexTexts.includes("全帳號統計"), codexTexts.join(" | "));
  assert.ok(codexTexts.includes("連用 57 天・最長 57 天"), codexTexts.join(" | "));

  // Cross-year since ("2025-10-29" with range[1] = "2026-11-26") -> "54 天・25/10 起"
  const crossYear = clone(SAMPLE);
  crossYear.since = "2025-10-29";
  const crossRes = await runWidget({ data: crossYear, scriptName: "AI Token 用量・Claude", widgetFamily: "medium" });
  assert.ok(collectTexts(crossRes.events.widget).includes("54 天・25/10 起"));

  // Legacy Mac JSON without active_days / since:
  // 1) calendar[0][1] === 0 -> derives "54 天・8/28 起"
  const legacyZeroStart = clone(SAMPLE);
  delete legacyZeroStart.active_days;
  delete legacyZeroStart.since;
  const legacyRes1 = await runWidget({ data: legacyZeroStart, scriptName: "AI Token 用量・Claude", widgetFamily: "medium" });
  assert.ok(collectTexts(legacyRes1.events.widget).includes("54 天・8/28 起"));

  // 2) calendar[0][1] > 0 -> falls back to "本機帳本"
  const legacyFullStart = clone(legacyZeroStart);
  legacyFullStart.calendar[0][1] = 100;
  const legacyRes2 = await runWidget({ data: legacyFullStart, scriptName: "AI Token 用量・Claude", widgetFamily: "medium" });
  assert.ok(collectTexts(legacyRes2.events.widget).includes("本機帳本"));

  // In-app Claude / Codex / Antigravity views show "連用" and cumulative scope subtitle
  const flatText = t => t.rows.flatMap(r => r.cells.flatMap(c => [c.title, c.sub].filter(Boolean))).join(" | ");
  await runWidget({
    data: SAMPLE,
    runsInWidget: false,
    runsInApp: true,
    settings: { checkUpdates: false },
    onSettingsTable: async t => {
      const switchTab = async lbl => {
        const b = t.rows[0].cells.find(c => c.kind === "button" && c.title.replace(/^● /, "") === lbl);
        assert.ok(b, `missing nav button ${lbl}`);
        await b.onTap();
      };
      await switchTab("Claude");
      const cl = flatText(t);
      assert.ok(cl.includes("連用 27 天") && cl.includes("54 天・8/28 起"), cl);
      assert.ok(!cl.includes("連續"), cl);

      await switchTab("Codex");
      const cx = flatText(t);
      assert.ok(cx.includes("連用 57 天") && cx.includes("全帳號統計"), cx);
      assert.ok(!cx.includes("連續"), cx);

      await switchTab("Agy");
      const ag = flatText(t);
      assert.ok(ag.includes("連用 14 天") && ag.includes("53 天・9/27 起"), ag);
      assert.ok(!ag.includes("連續"), ag);
    },
  });
});

let passed = 0;
for (const t of tests) {
  try {
    await t.fn();
    passed++;
    console.log(`PASS  ${t.name}`);
  } catch (err) {
    console.error(`FAIL  ${t.name}`);
    console.error(err);
    process.exitCode = 1;
  }
}
console.log(`\n${passed}/${tests.length} widget tests passed.`);
