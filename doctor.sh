#!/bin/bash
# AI 用量小工具健檢。安裝前後都可以跑，每一項印 [OK] / [!!]（必須修）/ [--]（建議，不影響基本功能）。
#   bash doctor.sh          全部檢查（安裝後）
#   bash doctor.sh --pre    只檢查安裝前需要的東西
#   bash doctor.sh --wait   等匯出第一次寫出資料（最多 90 秒）再檢查
# 結束碼：0 = 沒有必須修的項目；1 = 有。
set -uo pipefail

PRE=0; WAIT=0
for a in "$@"; do
  case "$a" in
    --pre) PRE=1 ;;
    --wait) WAIT=1 ;;
    -h|--help)
      echo "usage: bash doctor.sh [--pre] [--wait]"
      exit 0
      ;;
    *)
      echo "不認得的選項：$a" >&2
      exit 2
      ;;
  esac
done
HERE="$(cd "$(dirname "$0")" && pwd)"
DEST="${AI_USAGE_HOME:-$HOME/.ai-usage-widget}"
BIN="ai-usage-widget"
SCRIPT="AI Token 用量.js"
SCRIPTABLE="$HOME/Library/Mobile Documents/iCloud~dk~simonbs~Scriptable/Documents"
EXPORT_LABEL="${DOCTOR_EXPORT_LABEL:-ai-usage-widget.export}"
FAIL=0
ok()   { echo "[OK] $*"; }
bad()  { echo "[!!] $*"; FAIL=1; }
warn() { echo "[--] $*"; }

# ---- 安裝前 ----
if [ "$(uname)" != Darwin ]; then bad "這個工具只支援 macOS"
elif [ "$(sw_vers -productVersion | cut -d. -f1)" -lt 13 ]; then bad "需要 macOS 13 以上（這台是 $(sw_vers -productVersion)）"
else ok "macOS $(sw_vers -productVersion)"; fi
[ -f "$HERE/mac/$BIN" ] && ok "執行檔 mac/$BIN" || bad "找不到 mac/$BIN：請重新下載這個 repo"
find_cli() {
  local name="$1" c
  for c in \
    "$HOME/.local/bin/$name" \
    "$HOME/.local/share/fnm/aliases/default/bin/$name" \
    "$HOME/Library/Application Support/fnm/aliases/default/bin/$name" \
    "/opt/homebrew/bin/$name" \
    "/usr/local/bin/$name" \
    "$(command -v "$name" 2>/dev/null)"; do
    [ -n "$c" ] && [ -x "$c" ] && { echo "$c"; return 0; }
  done
  return 1
}
CLAUDE_BIN="$(find_cli claude || true)"
CODEX_BIN="$(find_cli codex || true)"
AGY_BIN="$(find_cli agy || true)"
n=$(find "$HOME/.claude/projects" -name '*.jsonl' 2>/dev/null | head -200 | wc -l | tr -d ' ')
if [ "$n" -gt 0 ]; then
  ok "找到 Claude Code 使用紀錄（~/.claude/projects）"
elif [ -s "$DEST/usage-daily.csv" ] || [ -n "$CODEX_BIN" ] || [ -n "$AGY_BIN" ]; then
  warn "沒有 ~/.claude/projects 使用紀錄（目前僅統計其他已安裝工具或既有帳本）"
else
  bad "沒有 Claude Code、Codex 或 Antigravity 使用紀錄：先使用任一支援的 CLI 再來"
fi
[ -n "$CLAUDE_BIN" ] && ok "claude CLI：${CLAUDE_BIN}（用來讀 Claude 5 小時／每週額度）" \
  || warn "沒有 claude CLI：Claude 額度頁會留空（其他頁不受影響）"
[ -n "$CODEX_BIN" ] && ok "codex CLI：${CODEX_BIN}（用來讀 ChatGPT 額度與 Codex 用量）" \
  || warn "沒有 codex CLI：各家頁與 Codex 頁不會顯示 Codex 資料（不影響 Claude）"
[ -n "$AGY_BIN" ] && ok "agy CLI：${AGY_BIN}（用來讀 Antigravity 額度）" \
  || warn "沒有 agy CLI：各家頁與 Antigravity 頁不會顯示 Antigravity 資料（不影響 Claude）"
[ -d "$HOME/Library/Mobile Documents/com~apple~CloudDocs" ] && ok "iCloud 雲碟已開啟" \
  || bad "iCloud 雲碟沒開：系統設定 → Apple 帳號 → iCloud → iCloud 雲碟，打開「同步這台 Mac」"
if [ -d "$SCRIPTABLE" ]; then ok "Scriptable 的 iCloud 資料夾存在"
else bad "還沒有 Scriptable 的 iCloud 資料夾：在 iPhone 安裝 Scriptable（App Store 免費）、打開一次並允許 iCloud，一兩分鐘後這台 Mac 會出現該資料夾"; fi
[ "$PRE" = 1 ] && { echo; [ "$FAIL" = 0 ] && echo "安裝前檢查通過。" || echo "請先處理 [!!] 項目。"; exit "$FAIL"; }

# ---- 安裝後 ----
echo
agent() {
  launchctl print "gui/$(id -u)/$1" >/dev/null 2>&1
}
if agent "$EXPORT_LABEL"; then
  code=$(launchctl print "gui/$(id -u)/$EXPORT_LABEL" | awk '/last exit code/ {print $NF; exit}')
  case "$code" in
    0|""|"exited)") ok "背景匯出（${EXPORT_LABEL}）已載入" ;;   # "(never exited)" = has not finished a run yet
    *) bad "背景匯出上次失敗（exit ${code}）：看 $DEST/export.log" ;;
  esac
else bad "背景匯出沒有載入：執行 bash install.sh"; fi

JSON="$SCRIPTABLE/ai-usage.json"
if [ "$WAIT" = 1 ]; then
  for _ in $(seq 1 45); do
    if [ -s "$JSON" ] && { [ ! -x "$DEST/$BIN" ] || "$DEST/$BIN" check "$JSON" >/dev/null 2>&1; }; then
      break
    fi
    sleep 2
  done
fi
if [ -x "$HERE/mac/$BIN" ] && [ -x "$DEST/$BIN" ] && ! cmp -s "$HERE/mac/$BIN" "$DEST/$BIN"; then
  warn "已安裝的 $DEST/$BIN 與 repo 的 mac/$BIN 不同：建議重跑 bash install.sh"
fi
if [ ! -x "$DEST/$BIN" ]; then
  bad "沒有 $DEST/$BIN：執行 bash install.sh"
elif [ -s "$JSON" ]; then
  "$DEST/$BIN" check "$JSON" || FAIL=1  # only reads it: only the background job may write it
else
  bad "還沒有 ai-usage.json：第一次匯出約需 10–30 秒，用 bash doctor.sh --wait 再看；仍沒有就看 $DEST/export.log"
fi
[ -f "$SCRIPTABLE/$SCRIPT" ] && ok "小工具腳本已在 Scriptable 資料夾" \
  || bad "Scriptable 資料夾裡沒有「$SCRIPT」：重跑 bash install.sh"

echo
if [ "$FAIL" = 0 ]; then
  echo "Mac 端完成。接著在 iPhone：打開 Scriptable 等「AI Token 用量」出現 → 主畫面加 Scriptable 小工具 → 編輯小工具選「AI Token 用量」（各家）或「AI Token 用量・Claude」等頁面腳本。"
else
  echo "請先處理 [!!] 項目。"
fi
exit "$FAIL"
