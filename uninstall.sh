#!/bin/bash
# 停掉並移除 AI 用量小工具的 Mac 背景服務。資料與腳本留在原處（要刪請自己刪 ~/.ai-usage-widget）。
set -uo pipefail
[ -z "${SKIP_LAUNCHCTL:-}" ] && launchctl bootout "gui/$(id -u)/ai-usage-widget.export" 2>/dev/null
rm -f "$HOME/Library/LaunchAgents/ai-usage-widget.export.plist"
[ -L "$HOME/.local/bin/ai-usage-widget" ] && rm -f "$HOME/.local/bin/ai-usage-widget"
echo "已移除 ai-usage-widget.export"
for old in export heartbeat keepawake; do
  f="$HOME/Library/LaunchAgents/claude-usage-widget.$old.plist"
  [ -f "$f" ] || continue
  [ -z "${SKIP_LAUNCHCTL:-}" ] && launchctl bootout "gui/$(id -u)/claude-usage-widget.$old" 2>/dev/null
  rm -f "$f"
done
echo "iPhone 上的小工具與 Scriptable 腳本請在手機上自行刪除。"
