import { spawn } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "..");
const PREVIEW_DIR = path.join(ROOT, "tools/preview");
const WIDGET_JS = path.join(ROOT, "ios/AI Token 用量.js");
const CHROME = process.env.CHROME_BIN || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";

let shots = false;
for (const arg of process.argv.slice(2)) {
  if (arg === "--shots") shots = true;
  else if (arg === "-h" || arg === "--help") {
    console.log("usage: node tools/verify_preview.mjs [--shots]");
    process.exit(0);
  } else {
    console.error(`verify_preview: unknown flag ${arg}`);
    process.exit(2);
  }
}

if (!fs.existsSync(CHROME)) {
  console.error(`Chrome not found at ${CHROME} (set CHROME_BIN to override)`);
  process.exit(1);
}

const MIME = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".json": "application/json; charset=utf-8",
};
const srv = http.createServer((req, res) => {
  const cleanUrl = (req.url || "/").split("?")[0];
  const rel = cleanUrl === "/" ? "index.html" : decodeURIComponent(cleanUrl.slice(1));
  if (rel === "w.js") {
    res.writeHead(200, { "Content-Type": MIME[".js"] });
    fs.createReadStream(WIDGET_JS).pipe(res);
    return;
  }
  const full = path.join(PREVIEW_DIR, rel);
  if (!full.startsWith(PREVIEW_DIR) || !fs.existsSync(full)) {
    res.writeHead(404);
    res.end();
    return;
  }
  res.writeHead(200, { "Content-Type": MIME[path.extname(full)] || "application/octet-stream" });
  fs.createReadStream(full).pipe(res);
});
await new Promise(r => srv.listen(0, "127.0.0.1", r));
const baseUrl = `http://127.0.0.1:${srv.address().port}/`;

const userDir = fs.mkdtempSync("/tmp/ai-usage-chrome-");
const chrome = spawn(CHROME, [
  "--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
  "--remote-debugging-port=0", `--user-data-dir=${userDir}`, "about:blank",
], { stdio: ["ignore", "pipe", "pipe"] });
const chromeExited = new Promise(resolve => chrome.once("exit", resolve));

const wsUrl = await new Promise((resolve, reject) => {
  let buf = "";
  const onData = d => {
    buf += d.toString();
    const m = buf.match(/DevTools listening on (ws:\/\/[^\s]+)/);
    if (m) resolve(m[1]);
  };
  chrome.stderr.on("data", onData);
  chrome.stdout.on("data", onData);
  setTimeout(() => reject(new Error("Chrome CDP timeout: " + buf)), 10000);
});

const targets = await (await fetch(wsUrl.replace(/^ws:/, "http:").replace(/\/devtools\/browser\/.*/, "/json/list"))).json();
const ws = new WebSocket(targets[0].webSocketDebuggerUrl);
await new Promise(r => ws.addEventListener("open", r, { once: true }));

let msgId = 0;
const pending = new Map();
let runtimeErrors = [];
ws.addEventListener("message", ev => {
  const m = JSON.parse(ev.data);
  if (m.id && pending.has(m.id)) {
    const { resolve, reject } = pending.get(m.id);
    pending.delete(m.id);
    if (m.error) reject(new Error(JSON.stringify(m.error)));
    else resolve(m.result);
    return;
  }
  if (m.method === "Runtime.exceptionThrown") {
    const d = m.params?.exceptionDetails;
    runtimeErrors.push(d?.exception?.description || d?.text || "Runtime.exceptionThrown");
  } else if (m.method === "Runtime.consoleAPICalled" && m.params?.type === "error") {
    const msg = (m.params.args || []).map(a => a.value ?? a.description ?? "").join(" ");
    runtimeErrors.push(msg || "console.error");
  }
});
const cdp = (method, params = {}) => new Promise((resolve, reject) => {
  const id = ++msgId;
  pending.set(id, { resolve, reject });
  ws.send(JSON.stringify({ id, method, params }));
});

await cdp("Page.enable");
await cdp("Runtime.enable");
await cdp("Emulation.setDeviceMetricsOverride", { width: 1200, height: 2600, deviceScaleFactor: 2, mobile: false });

let clockScriptId = null;
async function setFixedClock(iso) {
  if (clockScriptId) {
    await cdp("Page.removeScriptToEvaluateOnNewDocument", { identifier: clockScriptId });
    clockScriptId = null;
  }
  if (!iso) return;
  const ms = Date.parse(iso);
  const res = await cdp("Page.addScriptToEvaluateOnNewDocument", {
    source: `(() => {
      const RealDate = Date;
      const FIXED = ${ms};
      class FixedDate extends RealDate {
        constructor(...a) { super(...(a.length ? a : [FIXED])); }
        static now() { return FIXED; }
      }
      window.Date = FixedDate;
    })();`,
  });
  clockScriptId = res.identifier;
}

async function runCheck(label, query, wantCount = null) {
  runtimeErrors = [];
  await cdp("Page.navigate", { url: baseUrl + query });
  for (let i = 0; i < 80; i++) {
    const res = await cdp("Runtime.evaluate", {
      expression: `({ title: document.title, count: document.querySelectorAll('.widget').length, overs: [...document.querySelectorAll('.cell')].filter(c => c.querySelector('.widget.over')).map(c => c.querySelector('.cap')?.textContent) })`,
      returnByValue: true,
    });
    const v = res.result.value;
    if (v && v.title === "done") {
      if (runtimeErrors.length > 0) {
        console.error(`FAIL  ${label}: runtime errors=${runtimeErrors.length}`, runtimeErrors);
        process.exitCode = 1;
      } else if (wantCount !== null && v.count !== wantCount) {
        console.error(`FAIL  ${label}: count=${v.count}, want=${wantCount}`);
        process.exitCode = 1;
      } else if (v.overs.length > 0) {
        console.error(`FAIL  ${label}: count=${v.count} overs=${v.overs.length}`, v.overs);
        process.exitCode = 1;
      } else {
        console.log(`PASS  ${label}: count=${v.count} overs=0`);
      }
      return v;
    }
    await new Promise(r => setTimeout(r, 50));
  }
  throw new Error(`Timeout waiting for done on ${label} (${query})`);
}

try {
  await setFixedClock("2026-11-27T01:25:00+08:00");
  for (const screen of ["320x568", "360x780", "375x667", "375x812", "402x874", "428x926", "466x678"]) {
    await runCheck(`HOME fixed ${screen}`, `?data=sample.json&screen=${screen}`, 27);
  }
  for (const screen of ["320x568", "375x667", "375x812", "402x874", "466x678"]) {
    await runCheck(`LOCK fixed ${screen}`, `?data=sample.json&lock=1&screen=${screen}`, 12);
  }
  for (const screen of ["320x568", "402x874"]) {
    for (const extra of ["dark=1", "theme=warm", "theme=night", "theme=warm&dark=1", "transparent=1", "theme=night&transparent=1", "theme=warm&transparent=1", "cache_stale=1"]) {
      await runCheck(`HOME fixed ${screen} (${extra})`, `?data=sample.json&screen=${screen}&${extra}`, 27);
    }
  }

  await setFixedClock(null);
  for (const screen of ["320x568", "402x874"]) {
    await runCheck(`HOME live  ${screen}`, `?data=sample.json&screen=${screen}`, 27);
    await runCheck(`LOCK live  ${screen}`, `?data=sample.json&lock=1&screen=${screen}`, 12);
  }

  if (shots) {
    await setFixedClock("2026-11-27T01:25:00+08:00");
    const homePages = [
      ["Claude", "1-usage"],
      ["Claude 額度", "6-limits"],
      ["Claude 費用", "13-cost"],
      ["", "14-plans"],
      ["Codex", "15-codex"],
      ["Antigravity", "16-antigravity"],
      ["Antigravity 費用", "17-antigravity-cost"],
      ["Codex 額度", "18-codex-limits"],
      ["Antigravity 額度", "19-antigravity-limits"],
    ];
    const README_SHOTS = [
      ...homePages.flatMap(([pg, prefix]) => ["small", "medium", "large"].map(fam => ({
        out: `${prefix}-${fam}.png`,
        query: `?data=sample.json&pages=${encodeURIComponent(pg)}&only=${fam}&shot=1`,
      }))),
      { out: "10-theme-night-large.png", query: "?data=sample.json&pages=&only=large&theme=night&shot=1" },
      { out: "10-theme-night-medium.png", query: `?data=sample.json&pages=${encodeURIComponent("Claude 額度")}&only=medium&theme=night&shot=1` },
      { out: "11-theme-warm-large.png", query: "?data=sample.json&pages=Claude&only=large&theme=warm&shot=1" },
      { out: "11-theme-warm-medium.png", query: `?data=sample.json&pages=${encodeURIComponent("Claude 費用")}&only=medium&theme=warm&shot=1` },
      { out: "8-lock-circular.png", query: "?data=sample.json&lock=1&pages=&only=accessoryCircular&shot=1", pad: 8 },
      { out: "8-lock-rectangular.png", query: "?data=sample.json&lock=1&pages=&only=accessoryRectangular&shot=1", pad: 8 },
      { out: "8-lock-inline.png", query: "?data=sample.json&lock=1&pages=&only=accessoryInline&shot=1", pad: 8 },
    ];
    for (const s of README_SHOTS) {
      await runCheck(`SHOT ${s.out}`, s.query, 1);
      const boxRes = await cdp("Runtime.evaluate", {
        expression: `(() => {
          ${s.pad ? `document.body.style.padding = "${s.pad}px";` : ""}
          const r = document.body.getBoundingClientRect();
          return { x: r.x, y: r.y, width: r.width, height: r.height };
        })()`,
        returnByValue: true,
      });
      const clip = { ...boxRes.result.value, scale: 1 };
      const shot = await cdp("Page.captureScreenshot", { format: "png", clip });
      fs.writeFileSync(path.join(ROOT, "docs/images/widgets", s.out), Buffer.from(shot.data, "base64"));
      console.log(`SHOT  wrote ${s.out} (${clip.width}x${clip.height}@2x)`);
    }
  }
} finally {
  ws.close();
  chrome.kill("SIGKILL");
  await Promise.race([chromeExited, new Promise(r => setTimeout(r, 2000))]);
  srv.close();
  fs.rmSync(userDir, { recursive: true, force: true });
}
