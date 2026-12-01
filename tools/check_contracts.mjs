import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "..");

const read = rel => fs.readFileSync(path.join(ROOT, rel), "utf8");

function runCheck(name, fn) {
  try {
    fn();
    console.log(`PASS  ${name}`);
  } catch (err) {
    console.error(`FAIL  ${name}`);
    console.error(err);
    process.exitCode = 1;
  }
}

runCheck("VERSION file matches ios/AI Token 用量.js const VERSION", () => {
  const versionFile = read("VERSION").trim();
  const js = read("ios/AI Token 用量.js");
  const m = js.match(/const VERSION = "([^"]+)";/);
  assert.ok(m, "missing const VERSION in ios/AI Token 用量.js");
  assert.equal(versionFile, m[1]);
});

runCheck("page lists match across mac/export.go, ios/AI Token 用量.js, and tools/preview/index.html", () => {
  const goSrc = read("mac/export.go");
  const goMatch = goSrc.match(/var pages = \[\]string\{([^}]+)\}/);
  assert.ok(goMatch, "missing var pages in mac/export.go");
  const macPages = [...goMatch[1].matchAll(/"([^"]+)"/g)].map(m => m[1]);

  const jsSrc = read("ios/AI Token 用量.js");
  const jsMatch = jsSrc.match(/const PAGES = \[([\s\S]*?)\];/);
  assert.ok(jsMatch, "missing const PAGES in ios/AI Token 用量.js");
  const iosPages = [...jsMatch[1].matchAll(/\["([^"]+)",/g)].map(m => m[1]);

  const htmlSrc = read("tools/preview/index.html");
  const htmlMatch = htmlSrc.match(/const pages = \(Q\.get\("pages"\) \?\? \(Q\.get\("lock"\) \? "[^"]*" : "([^"]*)"\)\)\.split\(","\)/);
  assert.ok(htmlMatch, "missing default pages in tools/preview/index.html");
  const previewPages = htmlMatch[1].split(",").map(p => (p === "" ? "各家" : p));

  const expected = ["各家", ...macPages];
  assert.deepEqual(iosPages, expected);
  assert.deepEqual(previewPages, expected);
});

runCheck("WIDGET_WIDTHS.phone (13 entries) matches tools/preview/index.html PHONES", () => {
  const jsSrc = read("ios/AI Token 用量.js");
  const phoneBlock = jsSrc.match(/phone:\s*\[([\s\S]*?)\],\s*\n\s*pad:/);
  assert.ok(phoneBlock, "missing phone table in ios/AI Token 用量.js");
  const jsPhones = new Map();
  for (const m of phoneBlock[1].matchAll(/\[(\d+),\s*(\d+),\s*(\d+(?:\.\d+)?),\s*(\d+(?:\.\d+)?)\]/g)) {
    jsPhones.set(`${m[1]}x${m[2]}`, [Number(m[3]), Number(m[4])]);
  }
  assert.equal(jsPhones.size, 13, `expected 13 phones in WIDGET_WIDTHS.phone, got ${jsPhones.size}`);

  const htmlSrc = read("tools/preview/index.html");
  const htmlBlock = htmlSrc.match(/const PHONES = \{([\s\S]*?)\};/);
  assert.ok(htmlBlock, "missing PHONES table in tools/preview/index.html");
  const htmlPhones = new Map();
  for (const m of htmlBlock[1].matchAll(/"(\d+x\d+)":\s*\[(\d+(?:\.\d+)?),\s*(\d+(?:\.\d+)?),\s*(\d+(?:\.\d+)?),\s*(\d+(?:\.\d+)?)\]/g)) {
    htmlPhones.set(m[1], [Number(m[2]), Number(m[3])]);
  }

  assert.deepEqual([...htmlPhones.keys()].sort(), [...jsPhones.keys()].sort());
  for (const [k, [jsSmall, jsMed]] of jsPhones) {
    const [htmlSmall, htmlMed] = htmlPhones.get(k);
    assert.deepEqual([htmlSmall, htmlMed], [jsSmall, jsMed], `width mismatch on ${k}`);
  }
});

runCheck("cliDirs in mac/limits.go matches find_cli paths in doctor.sh", () => {
  const limitsSrc = read("mac/limits.go");
  const goBlock = limitsSrc.match(/func cliDirs\(home string\) \[\]string \{[\s\S]*?return \[\]string\{([\s\S]*?)\}/);
  assert.ok(goBlock, "missing cliDirs in mac/limits.go");
  const goDirs = goBlock[1]
    .split("\n")
    .map(l => l.trim())
    .filter(l => l && !l.startsWith("//"))
    .map(l => {
      const joinM = l.match(/filepath\.Join\(home,\s*"([^"]+)"\)/);
      if (joinM) return "$HOME/" + joinM[1];
      const litM = l.match(/^"([^"]+)"/);
      return litM ? litM[1] : "";
    })
    .filter(Boolean);

  const doctorSrc = read("doctor.sh");
  const shBlock = doctorSrc.match(/find_cli\(\) \{[\s\S]*?for c in \\([\s\S]*?)"\$\(command -v/);
  assert.ok(shBlock, "missing find_cli paths in doctor.sh");
  const shDirs = shBlock[1]
    .split("\n")
    .map(l => l.trim().replace(/\s*\\$/, ""))
    .filter(Boolean)
    .map(l => l.replace(/^"|"$/g, "").replace(/\/\$name$/, ""));

  assert.equal(goDirs.length, 5);
  assert.deepEqual(shDirs, goDirs);
});

runCheck("shell scripts pass bash -n syntax check", () => {
  execFileSync("bash", ["-n", "install.sh", "doctor.sh", "uninstall.sh", "mac/build.sh"], { cwd: ROOT });
});

runCheck("shell lifecycle (fresh install, env preservation, xml escape, migration, doctor, uninstall) in isolated HOME", () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "ai-usage-contracts-"));
  try {
    const home = path.join(tmp, "home");
    const dest = path.join(home, ".ai-usage-widget");
    const scriptable = path.join(home, "Library/Mobile Documents/iCloud~dk~simonbs~Scriptable/Documents");
    const cloudDocs = path.join(home, "Library/Mobile Documents/com~apple~CloudDocs");
    const localBin = path.join(home, ".local/bin");
    const oldDest = path.join(home, ".claude/token-usage");
    fs.mkdirSync(scriptable, { recursive: true });
    fs.mkdirSync(cloudDocs, { recursive: true });
    fs.mkdirSync(localBin, { recursive: true });
    fs.mkdirSync(oldDest, { recursive: true });
    for (const f of ["usage-daily.csv", "antigravity-daily.csv", "api-prices.json", "gemini-prices.json"]) {
      fs.writeFileSync(path.join(oldDest, f), `legacy-${f}\n`);
    }

    const baseEnv = {
      ...process.env,
      HOME: home,
      PATH: "/usr/bin:/bin:/usr/sbin:/sbin",
      SKIP_LAUNCHCTL: "1",
    };
    delete baseEnv.AI_USAGE_HOME;

    // 1. Fresh install + legacy migration
    execFileSync("bash", ["install.sh"], { cwd: ROOT, env: baseEnv });
    for (const f of ["usage-daily.csv", "antigravity-daily.csv", "api-prices.json", "gemini-prices.json"]) {
      assert.equal(fs.readFileSync(path.join(dest, f), "utf8"), `legacy-${f}\n`, `migrated ${f}`);
    }
    assert.ok(fs.lstatSync(path.join(localBin, "ai-usage-widget")).isSymbolicLink());
    assert.equal(fs.readlinkSync(path.join(localBin, "ai-usage-widget")), path.join(dest, "ai-usage-widget"));
    assert.ok(fs.existsSync(path.join(scriptable, "AI Token 用量.js")));

    const plist = path.join(home, "Library/LaunchAgents/ai-usage-widget.export.plist");
    execFileSync("plutil", ["-lint", plist]);

    // 2. Inject custom EnvironmentVariables, re-run install.sh, verify preservation
    const customEnv = { USAGE_WIDGET_SKIP_PAGES: "Codex,Claude 費用", USAGE_DAYS: "60" };
    execFileSync("plutil", ["-replace", "EnvironmentVariables", "-json", JSON.stringify(customEnv), plist]);
    execFileSync("bash", ["install.sh"], { cwd: ROOT, env: baseEnv });
    execFileSync("plutil", ["-lint", plist]);
    const extracted = JSON.parse(execFileSync("plutil", ["-extract", "EnvironmentVariables", "json", "-o", "-", plist], { encoding: "utf8" }));
    assert.deepEqual(extracted, customEnv);

    // 3. Special XML chars in AI_USAGE_HOME
    const xmlHome = path.join(tmp, "dir & <test>");
    execFileSync("bash", ["install.sh"], { cwd: ROOT, env: { ...baseEnv, AI_USAGE_HOME: xmlHome } });
    execFileSync("plutil", ["-lint", plist]);
    const prog0 = execFileSync("plutil", ["-extract", "ProgramArguments.0", "raw", "-o", "-", plist], { encoding: "utf8" }).trim();
    assert.equal(prog0, path.join(xmlHome, "ai-usage-widget"));

    // 4. doctor.sh flags & Codex-only --pre
    const bogus = spawnSync("bash", ["doctor.sh", "--unknown-flag"], { cwd: ROOT, env: baseEnv, encoding: "utf8" });
    assert.equal(bogus.status, 2);
    const help = spawnSync("bash", ["doctor.sh", "--help"], { cwd: ROOT, env: baseEnv, encoding: "utf8" });
    assert.equal(help.status, 0);

    const fakeCodex = path.join(localBin, "codex");
    fs.writeFileSync(fakeCodex, "#!/bin/sh\nexit 0\n");
    fs.chmodSync(fakeCodex, 0o755);
    const pre = spawnSync("bash", ["doctor.sh", "--pre"], { cwd: ROOT, env: baseEnv, encoding: "utf8" });
    assert.equal(pre.status, 0, `codex-only doctor --pre failed:\n${pre.stdout}\n${pre.stderr}`);
    assert.ok(pre.stdout.includes("[--] 沒有 ~/.claude/projects 使用紀錄"), pre.stdout);

    // 5. uninstall.sh cleanup (keep stdout clean / ignore launchctl errors under non-GUI test)
    execFileSync("bash", ["uninstall.sh"], { cwd: ROOT, env: baseEnv });
    assert.equal(fs.existsSync(plist), false);
    assert.equal(fs.existsSync(path.join(localBin, "ai-usage-widget")), false);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});
