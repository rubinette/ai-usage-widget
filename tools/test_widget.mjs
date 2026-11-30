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
    loadString() { return Promise.reject(new Error("offline test")); }
  }
  class UITableRow {
    constructor() { this.cells = []; }
    addText(title, sub) { const c = { kind: "text", title, sub, centerAligned() {} }; this.cells.push(c); return c; }
    addButton(title) { const c = { kind: "button", title, centerAligned() {} }; this.cells.push(c); return c; }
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
    present() { return Promise.resolve(); }
  }

  const makeFM = base => ({
    documentsDirectory: () => base,
    cacheDirectory: () => base,
    joinPath: (a, b) => a + "/" + b,
    fileExists: p => files.has(p),
    downloadFileFromiCloud: async () => {},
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
    module: { filename: "/icloud/AI Token 用量.js" },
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
      const findThemeBtn = () => t.rows.find(r => r.cells[0]?.title?.startsWith("主題："));
      const findTransBtn = () => t.rows.find(r => r.cells[0]?.title === "☐  透明背景" || r.cells[0]?.title === "☑︎  透明背景");
      const tapPreview = async () => {
        await t.rows[1].cells[2].onTap(); // 各家 -> medium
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
