#!/bin/bash
# AI 用量小工具：Mac 端安裝。
#   bash install.sh    安裝用量匯出背景服務；需要 macOS 13 以上
# 可重複執行：已裝過的服務會先停掉再換成新版，並自動從舊版 claude-usage-widget 遷移資料。
set -euo pipefail

if [ "$#" -gt 0 ]; then
  echo "不認得的選項：$1" >&2
  exit 2
fi

HERE="$(cd "$(dirname "$0")" && pwd)"
DEST="${AI_USAGE_HOME:-$HOME/.ai-usage-widget}"
OLD_DEST="$HOME/.claude/token-usage"
AGENTS="$HOME/Library/LaunchAgents"
SCRIPTABLE="$HOME/Library/Mobile Documents/iCloud~dk~simonbs~Scriptable/Documents"
PREFIX="ai-usage-widget"
OLD_PREFIX="claude-usage-widget"

BIN="ai-usage-widget"
SCRIPT="AI Token 用量.js"
[ -x "$HERE/mac/$BIN" ] || { echo "找不到 mac/$BIN：請重新下載這個 repo。" >&2; exit 1; }
[ -d "$HOME/.claude/projects" ] || echo "提醒：還沒有 ~/.claude/projects，用過 Claude Code 之後才會有 Claude Code 用量資料。"

mkdir -p "$DEST" "$AGENTS"

# 先停掉舊版服務，再遷移帳本與快取，避免遷移時舊行程同時寫入。
for old in "$OLD_PREFIX.export" "$OLD_PREFIX.heartbeat" "$OLD_PREFIX.keepawake"; do
  f="$AGENTS/$old.plist"
  [ -f "$f" ] || continue
  [ -z "${SKIP_LAUNCHCTL:-}" ] && launchctl bootout "gui/$(id -u)/$old" 2>/dev/null || true
  rm -f "$f"
  echo "已移除舊版服務 $old"
done

if [ -d "$OLD_DEST" ] && [ "$OLD_DEST" != "$DEST" ]; then
  migrated=0
  for f in usage-daily.csv antigravity-daily.csv api-prices.json gemini-prices.json; do
    if [ -f "$OLD_DEST/$f" ] && [ ! -f "$DEST/$f" ]; then
      cp -p "$OLD_DEST/$f" "$DEST/$f"
      migrated=1
    fi
  done
  [ "$migrated" = 1 ] && echo "已從 ${OLD_DEST} 複製既有的帳本與牌價快取到 ${DEST}。"
fi

cp "$HERE/ios/$SCRIPT" "$DEST/"
# 先複製成新檔再改名：背景服務可能正在執行舊的那份。用瀏覽器下載的 ZIP 會帶「隔離」標記，
# macOS 會直接終止沒有公證的執行檔，所以拿掉複製過去那份的標記。
cp "$HERE/mac/$BIN" "$DEST/$BIN.new"
xattr -d com.apple.quarantine "$DEST/$BIN.new" 2>/dev/null || true
mv -f "$DEST/$BIN.new" "$DEST/$BIN"
if [ -d "$HOME/.local/bin" ]; then
  LINK="$HOME/.local/bin/$BIN"
  if [ ! -e "$LINK" ] || [ -L "$LINK" ]; then
    ln -sf "$DEST/$BIN" "$LINK"
    echo "已建立終端機捷徑 ${LINK}（可直接執行 ${BIN} status）"
  fi
fi
rm -f "$DEST/export_usage.py" "$DEST/heartbeat.py" "$DEST/heartbeat.json" "$DEST/heartbeat.log"
mkdir -p "$DEST/preview" && cp "$HERE/tools/preview/index.html" "$DEST/preview/"

# 小工具腳本放進 Scriptable 的 iCloud 資料夾（要先在 iPhone 裝 Scriptable 並開過一次）。
if [ -d "$SCRIPTABLE" ]; then
  cp "$HERE/ios/$SCRIPT" "$SCRIPTABLE/"
  if [ -f "$SCRIPTABLE/claude-usage-settings.json" ] && [ ! -f "$SCRIPTABLE/ai-usage-settings.json" ]; then
    cp "$SCRIPTABLE/claude-usage-settings.json" "$SCRIPTABLE/ai-usage-settings.json"
  fi
  rm -f "$SCRIPTABLE/Claude Token 用量.js" "$SCRIPTABLE"/Claude\ Token\ 用量・*.js \
    "$SCRIPTABLE/claude-usage.json" "$SCRIPTABLE/claude-usage-state.json"
  [ -f "$SCRIPTABLE/ai-usage-settings.json" ] && rm -f "$SCRIPTABLE/claude-usage-settings.json"
  echo "已把小工具腳本放進 Scriptable 的 iCloud 資料夾。"
else
  echo "還沒有 Scriptable 的 iCloud 資料夾：請在 iPhone 安裝 Scriptable、打開一次並允許 iCloud。"
  echo "資料夾出現後，背景匯出會在 5 分鐘內自動放好小工具腳本，不用重跑本腳本。"
fi

xml_escape() {
  local s="$1"
  s="${s//&/&amp;}"
  s="${s//</&lt;}"
  s="${s//>/&gt;}"
  s="${s//\"/&quot;}"
  s="${s//\'/&apos;}"
  printf '%s' "$s"
}

file="$AGENTS/$PREFIX.export.plist"
existing_env=""
if [ -f "$file" ]; then
  existing_env="$(plutil -extract EnvironmentVariables json -o - "$file" 2>/dev/null || true)"
fi
dest_xml="$(xml_escape "$DEST")"
{
  echo '<?xml version="1.0" encoding="UTF-8"?>'
  echo '<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">'
  echo '<plist version="1.0"><dict>'
  echo "  <key>Label</key><string>$PREFIX.export</string>"
  echo '  <key>ProgramArguments</key><array>'
  echo "    <string>${dest_xml}/${BIN}</string>"
  echo '    <string>export</string>'
  echo '  </array>'
  echo '  <key>RunAtLoad</key><true/>'
  echo '  <key>StartInterval</key><integer>300</integer>'
  echo '  <key>Nice</key><integer>10</integer>'
  echo '  <key>LowPriorityIO</key><true/>'
  echo "  <key>StandardOutPath</key><string>${dest_xml}/export.log</string>"
  echo "  <key>StandardErrorPath</key><string>${dest_xml}/export.log</string>"
  echo '</dict></plist>'
} > "$file"
if [ -n "$existing_env" ]; then
  plutil -replace EnvironmentVariables -json "$existing_env" "$file"
fi
plutil -lint "$file" >/dev/null
if [ -z "${SKIP_LAUNCHCTL:-}" ]; then
  launchctl bootout "gui/$(id -u)/$PREFIX.export" 2>/dev/null || true
  launchctl bootstrap "gui/$(id -u)" "$file"
fi
echo "已安裝 $PREFIX.export"

echo
echo "完成。Mac 每 5 分鐘把用量寫到 iCloud 的 Scriptable 資料夾（ai-usage.json）。"
echo "第一次執行約需 10–30 秒；記錄在 $DEST/export.log。"
if [ -d "$OLD_DEST" ] && [ "$OLD_DEST" != "$DEST" ]; then
  echo "舊資料夾 $OLD_DEST 仍保留備份，確認新版正常運作後可自行刪除；iPhone 主畫面小工具請重新選擇「AI Token 用量」（各家）或「AI Token 用量・Claude」等頁面腳本。"
fi
echo "接著照 README 的「iPhone 端」把小工具加到主畫面。"
