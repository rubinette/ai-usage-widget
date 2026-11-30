#!/bin/bash
# 測試並編出 mac/claude-usage-widget（arm64＋x86_64 的 universal 執行檔），install.sh 直接複製這個檔案。
# 改了 Go 原始碼就重跑一次，把執行檔和原始碼一起 commit。
#   bash mac/build.sh           測試、編譯、覆蓋 mac/claude-usage-widget
#   bash mac/build.sh --check   測試、編到暫存資料夾，確認 commit 的執行檔就是現在的原始碼編出來的
# 固定 Go 版本且不寫入建置路徑與 git 資訊，同一份原始碼在任何一台 Mac 都編出相同的檔案。
set -euo pipefail
cd "$(dirname "$0")"
export GOTOOLCHAIN=go1.27.1 CGO_ENABLED=0 GOOS=darwin
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

go vet ./...
go test ./...
for arch in arm64 amd64; do
  GOARCH=$arch go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$tmp/$arch" .
done
lipo -create -output "$tmp/claude-usage-widget" "$tmp/arm64" "$tmp/amd64"

if [ "${1:-}" = --check ]; then
  cmp -s "$tmp/claude-usage-widget" claude-usage-widget \
    || { echo "mac/claude-usage-widget 和原始碼不同步：執行 bash mac/build.sh 後一起 commit" >&2; exit 1; }
  echo "mac/claude-usage-widget 與原始碼一致"
else
  mv "$tmp/claude-usage-widget" claude-usage-widget
  echo "已更新 mac/claude-usage-widget（$(du -h claude-usage-widget | cut -f1)）"
fi
