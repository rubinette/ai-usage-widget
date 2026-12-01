# CLAUDE.md

This file provides guidance to AI coding agents (Claude Code, Codex, Antigravity, Cursor, etc.) when working with this repository.

這份檔案前半是**替使用者安裝**的流程（AGENTS.md、README、PROMPT.md 都叫代理照這裡做）；
後半「開發（維護者）」是改程式時要知道的架構與指令。

# 給 AI 代理的自動設定流程

使用者把這個 repo 交給你，意思是：**在這台 Mac 裝好 AI 用量小工具（支援 Claude Code、Codex 與 Antigravity CLI），驗證通過，並帶他完成 iPhone 上無法自動化的幾步。**
用使用者的語言回覆（預設繁體中文）。照下列順序做，每一步的實際輸出要看過再往下。

## 完成條件

1. `bash doctor.sh` 結束碼 0（沒有 `[!!]`）。
2. 使用者已在 iPhone 主畫面看到小工具，或你已給他下方「iPhone 步驟」並說明只剩這幾步。

## 步驟

### 0. 取得 repo

若目前資料夾不是這個 repo，先放到固定位置（已存在就 `git -C ~/ai-usage-widget pull`）：

```bash
git clone https://github.com/rubinette/ai-usage-widget ~/ai-usage-widget && cd ~/ai-usage-widget
```

### 1. 安裝前檢查

```bash
bash doctor.sh --pre
```

- `[!!] 沒有 Claude Code 使用紀錄`：請使用者先用過 `claude` CLI 再來。
- `[!!] iCloud 雲碟沒開`／`還沒有 Scriptable 的 iCloud 資料夾`：這兩項需要使用者動手（見「iPhone 步驟」第 1 步）。
  **Scriptable 資料夾不必等**：可以先安裝，資料夾出現後背景匯出會在 5 分鐘內自動放好小工具腳本。
- `[--]` 項目只影響部分頁面，告知即可。

### 2. 安裝

```bash
bash install.sh
```

若使用者原本裝過舊版 `claude-usage-widget`，`install.sh` 會自動停掉舊服務、把 `~/.claude/token-usage/` 的帳本與牌價快取複製到 `~/.ai-usage-widget/`、遷移 Scriptable 設定並清理舊版腳本。

### 3. 驗證

```bash
bash doctor.sh --wait
```

必須沒有 `[!!]`。失敗時看 `~/.ai-usage-widget/export.log`，修好後重跑。

**第一次安裝（或從舊版升級）會跳出一個 macOS 授權視窗**，詢問是否允許 `ai-usage-widget` 取用 iCloud 雲碟（Scriptable）的檔案。
安裝前先提醒使用者看著螢幕，跳出來就按「允許」。沒按之前，匯出每次卡 2 分鐘後失敗（doctor 顯示「背景匯出上次失敗（exit 1）」，
`export.log` 有說明）；按了之後下一次匯出就成功，之後更新 Mac 端也不必再按。

要立刻重跑匯出：

```bash
launchctl kickstart -k gui/$(id -u)/ai-usage-widget.export
```

### 4. 帶使用者做 iPhone 步驟

把下面這段（必要時依 doctor 結果調整）交給使用者：

1. iPhone 從 App Store 安裝 **Scriptable**（免費），打開一次；設定 → Apple 帳號 → iCloud → iCloud 雲碟要開著。
2. 在 Scriptable 腳本清單等「**AI Token 用量**」出現（iCloud 同步可能 1–5 分鐘），點一下執行，選一頁預覽。
3. 長按主畫面空白處 → 左上「＋」→ 搜尋 **Scriptable** → 選尺寸（建議「大」）→ 加入小工具。
4. 長按新的小工具 →「編輯小工具」→ Script 從清單選頁面：「AI Token 用量」＝各家額度頁，「AI Token 用量・Claude」＝Claude 用量頁，
   「AI Token 用量・Claude 額度／Claude 費用／Codex／Codex 額度／Antigravity／Antigravity 額度／Antigravity 費用」＝各頁
   （Mac 的背景匯出自動放好這 8 份頁面腳本）。不需要填 Parameter。「各家」並排顯示 Claude、ChatGPT（Codex）與 Antigravity 的額度，
   這台 Mac 有登入過的 `codex` 或 `agy` 才有後兩家；「Antigravity」與「Antigravity 費用」頁讀這台 Mac 的 `agy` CLI 本機對話紀錄。
5. 想看多頁：加多個小工具疊成「智慧型堆疊」，上下滑切換。
6. 選用：鎖定畫面小工具（長按鎖定畫面 → 自訂 → 加 Scriptable 小工具）、Siri 語音摘要（見 README「Siri 語音摘要」）。

然後問使用者有沒有看到；看到就完成。

## 規則（一定要遵守）

- **不要從終端機直接執行 `ai-usage-widget export` 寫 iCloud 的 `ai-usage.json`。** 由互動 shell 建立的 iCloud 檔，之後背景服務可能永遠卡在開檔。
  要重跑匯出用上面的 `launchctl kickstart`；要手動測試加 `USAGE_WIDGET_DIR=/tmp/某資料夾` 寫到別處。
- 不讀取、不印出任何登入憑證或 token；額度只透過各家自己的 CLI 取得：`claude -p /usage --no-session-persistence`、
  `codex app-server` 的 `account/rateLimits/read`、`agy -p /usage`。
- 只動這個工具自己的檔案：`~/.ai-usage-widget/`、`~/Library/LaunchAgents/ai-usage-widget.export.plist`、
  Scriptable 資料夾裡的 `AI Token 用量*.js`、`ai-usage.json`、`ai-usage-settings.json` 與 `ai-usage-state.json`（及升級時遷移舊版 `claude-usage-*` 檔案）。不要改使用者其他的 LaunchAgent 或系統設定。
- 不要替使用者在 App Store 下載、登入或購買任何東西；iPhone 上的步驟由使用者自己做。

## 疑難排解

| 症狀 | 處理 |
| --- | --- |
| iPhone 看不到「AI Token 用量」腳本 | Mac 上 `ls ~/Library/Mobile\ Documents/iCloud~dk~simonbs~Scriptable/Documents/`；有檔案就是 iCloud 還沒同步到手機，請使用者打開 Scriptable 等一下 |
| 小工具顯示「暫時讀不到用量資料」 | `bash doctor.sh`；通常是 `ai-usage.json` 還沒產生或 iCloud 還沒同步 |
| 小工具右上角時間變橘色 | 超過 90 分鐘沒更新：Mac 睡著、關機，或 iCloud 延遲 |
| 額度頁「這次沒讀到額度」 | 沒有登入訂閱方案的 `claude` CLI；請使用者在終端機執行 `claude` 登入一次 |
| 小工具左右兩邊被邊框切掉 | 機型不在 `ios/AI Token 用量.js` 的 `WIDGET_WIDTHS`：請使用者在小工具的 Parameter 填「尺規」並截圖（摺疊機摺起來、打開各一張）。小工具寬度＝截圖上的像素寬 ÷ 螢幕倍率；尺上方那行是程式看到的螢幕尺寸，用它當表的鍵 |
| 通知沒跳出來 | Scriptable 開在前景時 iOS 不跳橫幅（測試通知已改成 5 秒後送出）；開著專注模式時通知會收進「專注模式期間」，請使用者把 Scriptable 加進該專注模式允許的 App。設定頁「查看已排定與已送出的通知」可確認有沒有排上 |
| 背景匯出上次失敗，`export.log` 寫「卡住超過 2 分鐘」 | macOS 在等使用者允許 `ai-usage-widget` 取用 iCloud 雲碟的檔案：請使用者找螢幕上的授權視窗按「允許」，再用上面的 `launchctl kickstart` 重跑 |
| 「各家」頁的 ChatGPT 或 Antigravity 寫「這次沒讀到額度」 | 這台 Mac 找到了 `codex` 或 `agy`，但查詢失敗，原因在 `export.log`。通常是沒登入：請使用者在終端機執行 `codex` 或 `agy` 登入一次 |
| 「各家」頁只有 Claude | 這台 Mac 沒有 `codex` CLI 也沒有 `agy` CLI，正常 |
| 「Codex」頁說沒找到 Codex 或讀不到 | 同上；有 `codex` CLI 的話看 `export.log`，太舊的 `codex` 不認得 `account/usage/read`，請使用者更新 `codex` |
| 「Antigravity」頁寫「沒找到 Antigravity」或「還沒有用量」 | 還沒裝 `agy` CLI，或本機只有舊版未記錄 token 的對話；只計這台 Mac 的 `agy` CLI 本機紀錄，不含遠端代理 |
| 「Codex」頁的數字比預期少、沒有今天 | 正常：OpenAI 的每日統計晚一到兩天，日期以 UTC 劃分 |
| 要移除 | `bash uninstall.sh`，再請使用者在 iPhone 刪掉小工具與腳本 |

# 開發（維護者）

Mac 端是 Go（`mac/`，只用標準函式庫），編成 universal 執行檔 `mac/ai-usage-widget` 跟原始碼一起 commit，使用者不用裝 Go；
iPhone 端是單一 Scriptable 腳本。驗證靠 `go test`、預覽器與 `doctor.sh`；CHANGELOG 每一版最後一條「驗證：」寫實際怎麼驗的。

## 架構

```
ai-usage-widget export（launchd 每 5 分鐘）→ iCloud Scriptable/ai-usage.json → ios/AI Token 用量.js（iPhone）
```

- **`ai-usage.json` 是兩端唯一的介面。** 欄位是 `mac/summary.go` 的 `summary` 型別（`summarize` 與 `export` 組出來），小工具各頁直接讀。
  加欄位要兩邊一起改，並補進 `tools/preview/sample.json`。手機上的腳本和 Mac 的匯出可能不是同一版，
  所以頁面讀新欄位時要能處理沒有該欄位的情況（例：`costPage` 沒有 `d.costs` 就改顯示 `oldData`）。
- `export`（`export.go`）：掃 `~/.claude/projects/**/*.jsonl`（同一則回覆可能出現在多行，用 message id＋request id 去重），
  與 `usage-daily.csv` 帳本合併（每列取較大值，逐字稿被清掉後歷史仍在），再組 `summary`（近 30 天費用優先用逐字稿精算，已清理的天數退回帳本按 `share1h` 估算）。
  帳本、`api-prices.json` 與 `gemini-prices.json`（`prices.go`：每天最多用 `curl` 抓一次官方定價頁，失敗退回內建 `builtinPrices`／`builtinGeminiPrices`）、`scan-cache.gob`（`scancache.go`：依檔案 `(path, size, mtime)` 快取 Claude 與 Antigravity 逐字稿的已解析回覆，略過未變動的歷史檔同時保留跨檔去重）以及暫存最近 60 分鐘內最後一筆有效額度與 Codex 統計的 `last-good.json`（`cache.go`：短暫離線或剛喚醒查詢失敗時沿用舊值，未安裝的 CLI 不會被補回）都放在**執行檔旁邊**；`export.log` 超過 256 KB 時會自動截斷保留最新 128 KB。
  排行榜用 `ordered`（記得插入順序的 map）排序，同分時依第一次出現的順序；資料夾依名稱順序讀（舊的 Python 版跟著 APFS 的雜湊順序，同分時每台 Mac 結果不同）。這兩點決定同分時誰排前面，改了 golden test 會變。
- 逐字稿是外部格式：每行解碼到只含需要欄位的 struct，用 `decode()` 容忍個別欄位型別不符（保留其他欄位），不要改成嚴格解碼。
- 額度都靠各家自己的 CLI，本程式不碰登入：Claude 是 `planLimits()`（`limits.go`），ChatGPT 與 Antigravity 是 `otherPlans()`（`others.go`，寫進 `others`，「各家」頁）。
  Claude 的額度留在 `limits`，不併進 `others`：舊版手機腳本把 `limits` 全當成 Claude 的，還會找「5 小時」這個標籤。
  找不到 CLI 就不列；找到但失敗就列一筆空的 `limits`，手機顯示「這次沒讀到」。CLI 依 `findCLI()` 的順序找（launchd 的 PATH 只有系統路徑）。
  golden test 的每個 case 都要在 `home/.local/bin/` 放 `claude`、`codex`、`agy` 三個替身，少一個就會跑到開發者 Mac 上真的 CLI。
- Codex 每天的 token 數（`codex` 欄位，「Codex」頁）來自同一次 `codex app-server` 的 `account/usage/read`，是 OpenAI 對整個帳號的統計。
  不讀本機的 `~/.codex/sessions`：結束的對話是 zstd 壓縮檔（Go 標準函式庫沒有解壓縮器），只有這台 Mac 的用量，
  而且 Codex Desktop 會把 Claude Code 的對話匯入成同樣格式的檔案，照算會重複。代價是統計晚一到兩天、日期以 UTC 劃分。
- Antigravity 每天的 token 數與 API 估價（`antigravity` 欄位，「Antigravity」與「Antigravity 費用」頁）來自本機 `~/.gemini/antigravity-cli/brain/*/.system_generated/logs/transcript.jsonl`
  的 `PLANNER_RESPONSE`（`agy` 沒有伺服器端每日 token 統計介面；子代理各自成檔不重複、`/fork` 依 step/時間/模型/token 去重），並與執行檔旁的 `antigravity-daily.csv` 帳本合併保留歷史；費用依每則回覆的提示長度比對 `gemini-prices.json`（支援 `> 200k` 長提示價）與 `api-prices.json`（Antigravity 內選用帶階級後綴的 Claude 模型亦先正規化再查表）後放進 `antigravity.costs`，已清理對話的歷史列退回帳本基本費率估算。
- `export` 查詢各家 CLI 額度時，`planLimits`（`claude`）與 `otherPlans` 內的 `codexSession`／`agyLimits` 各自在獨立 goroutine 並行執行（各自寫入獨立變數，不共享可變狀態）。
- Mac CLI 除 `export` 與 `check` 外另有唯讀的 `status [--compact] [--json] [-p PROVIDER] [-w [SEC]] [FILE]`（`mac/status.go`），預設讀取 iCloud Scriptable（或 `USAGE_WIDGET_DIR`）的 `ai-usage.json`。
- `install.sh` 把 `mac/ai-usage-widget` 和 `.js` **複製**到 `~/.ai-usage-widget/`（先複製成新檔再改名、拿掉下載的隔離標記），若 `~/.local/bin` 存在會順便建立 `ai-usage-widget` symlink（`uninstall.sh` 會清除），
  再裝 `export` LaunchAgent（並自動遷移舊版 `~/.claude/token-usage/` 與 `claude-usage-*` 設定）。改了 repo 裡的檔案，背景服務還是跑舊的，要重跑 `bash install.sh`。
- 頁面：一份腳本畫九頁。`PAGES` 與 `pickPage()` 決定頁面，小工具的 Parameter 優先，沒填就用腳本檔名「・」後的頁名（`pageFromName()`）。
  「AI Token 用量・<頁名>.js」是每次匯出從主腳本複製的（`copyScripts`，內容不同才重寫），所以一鍵更新只改主腳本，其他頁等下一次匯出才跟上。
  沒填 Parameter 的主腳本是「各家」頁；顯示 Claude Code 資料的頁名都有「Claude」。`pickPage()` 先比對特定頁、最後才比對 `claude`，
  所以「Claude 額度」是額度頁、只有「Claude」才是用量頁。改過的頁名放進 `export.go` 的 `retiredPages`，匯出時會刪掉舊名的複本。
- **新增一頁要改**：頁面函式、`PAGES`、`pickPage()`、`export.go` 的 `pages` 清單、腳本開頭註解、README 頁面表與模擬圖、本檔 iPhone 步驟第 4 步。
- **預覽器 `tools/preview/index.html` 自己實作了一套假的 Scriptable API**（`ListWidget`、`DrawContext`、`FileManager`、`Device`、`Script`…）。
  腳本用到新的 Scriptable API，就要在預覽器補上，不然整個預覽跑不起來。小工具尺寸表有兩份：腳本的 `WIDGET_WIDTHS` 和預覽器的 `PHONES`，
  加機型兩邊都要加；`&screen=` 只吃 `PHONES` 裡有的鍵。
- 更新機制：腳本的 `REPO` 指向 fork `rubinette/ai-usage-widget`。手機每 12 小時讀 `main` 分支的 `VERSION`，一鍵更新下載 `main` 分支的腳本，
  **所以推上 `main` 等於發布**。

## 指令

```bash
cd mac && go test -race -count=1 ./...                                 # golden test 與單元測試（含資料競爭檢查）
cd mac && go test -run 'TestExport/full' ./...                       # 只跑一個 case
cd mac && go test -run TestExport -update ./...                      # 刻意改了輸出時，重寫各 case 的 want/（改完看 git diff）
bash mac/build.sh                                                    # vet、測試、重編 mac/ai-usage-widget（改 Go 之後一定要跑）
bash mac/build.sh --check                                            # commit 前確認執行檔與原始碼同步
node --check --input-type=module < "ios/AI Token 用量.js"             # JS 語法檢查（腳本用 top-level await）
node tools/test_widget.mjs                                           # 無需 iPhone 的小工具行為測試（路由、鎖定畫面、Siri、通知、主題重置）
node tools/verify_preview.mjs                                        # 無頭 Chrome 版面溢出檢查（淺色／深色／主題／快取過時／鎖定畫面，加 --shots 重截全部 34 張 README 模擬圖）
node tools/check_contracts.mjs                                       # 跨檔契約檢查（VERSION、頁面清單、手機寬度、CLI 路徑、Shell 語法與隔離生命週期）
```

`.github/workflows/ci.yml` 會在 `push main` 與 PR 時於 `macos-latest` 自動執行上述檢查。

改 Go 一定要重編並把 `mac/ai-usage-widget` 一起 commit：install.sh 只複製這個檔案，不會編譯。
`build.sh` 固定 Go 版本（`GOTOOLCHAIN=go1.27.1`），同一份原始碼在任何一台 Mac 都編出相同的檔案，所以 `--check` 才有意義。
Go 1.27 編出的執行檔需要 macOS 13 以上。

手動跑匯出：執行檔會把帳本和牌價快取寫在自己旁邊，所以先編到暫存資料夾再跑，不會弄髒 repo，也不會寫到 iCloud（約 5 秒；額度會實際執行 `claude -p /usage`、`codex`、`agy`）：

```bash
d=$(mktemp -d) && (cd mac && go build -o "$d/ai-usage-widget" .) && USAGE_WIDGET_DIR="$d" USAGE_WIDGET_PRICE_FETCH=0 "$d/ai-usage-widget" export
cp "$d/ai-usage.json" tools/preview/    # 想用自己的資料預覽時（預覽網址拿掉 ?data=sample.json）
```

golden test 的 case 格式寫在 `mac/export_test.go` 的 `TestExport` 註解。`EXPORT_CASES=<glob>` 可以拿同樣格式的資料夾（例如自己資料的快照）來跑。

測安裝腳本：`install.sh` 一定會寫 `$HOME/Library/LaunchAgents` 與 Scriptable 資料夾（`AI_USAGE_HOME` 只換掉 `~/.ai-usage-widget`），
所以要把 `HOME` 換成暫存資料夾：`HOME=$(mktemp -d) SKIP_LAUNCHCTL=1 bash install.sh`。

環境變數：`USAGE_WIDGET_DIR`（輸出資料夾）、`USAGE_DAYS`（帳本回看天數，預設 90）、`USAGE_WIDGET_PRICE_FETCH=0`、`USAGE_WIDGET_PAGE_SCRIPTS=0`、`USAGE_WIDGET_SKIP_PAGES`（以逗號分隔要略過的頁名，用 `export.go` 的 `pages` 裡的名稱，例如 `Codex,Claude 費用`）、`AI_USAGE_HOME`（Mac 端安裝目錄）；
`doctor.sh` 可用 `DOCTOR_EXPORT_LABEL` 換檢查的服務名稱。

預覽器（不需要 iPhone；只要一個靜態網頁伺服器，有 `python3` 就用下面這行，任何靜態伺服器都可以）：

```bash
cp "ios/AI Token 用量.js" tools/preview/w.js
cd tools/preview && python3 -m http.server 8765   # 開 http://127.0.0.1:8765/?data=sample.json
```

- 預設畫各家、Claude、Claude 額度、Claude 費用、Codex、Codex 額度、Antigravity、Antigravity 額度、Antigravity 費用 9 頁。指定部分頁面加 `&pages=Claude,Claude 額度`，空字串代表主腳本的各家頁。
  `&only=small|medium|large`、`&lock=1`（鎖定畫面，預設畫各家／Claude／Codex／Antigravity 四組）、`&dark=1`（深色模式）、`&screen=393x852`、`&theme=`、`&shot=1`（只畫小工具、不加說明，README 的圖這樣截）。
- 內容超出小工具寬或高時會加紅框，說明文字會出現「⚠ 寬了／超出 N px」，這就是要修的地方。畫完後 `document.title` 會變成 `done`。

## 慣例

- 使用者看得到的字串、README、CHANGELOG 寫繁體中文；程式註解寫英文。
- Commit 訊息用 `feat:`／`fix:`／`docs:`／`chore:` 加英文摘要，有改版本號時在後面括號寫版本，例：`fix: ... (2026.11.29)`。

## 發布新版時

改了 `ios/AI Token 用量.js` 就要同時把腳本裡的 `const VERSION` 與 repo 根目錄的 `VERSION` 改成同一個新版本號
（`YYYY.M.D`，同一天第二版起加 `.1`、`.2`），否則使用者的小工具不會提示更新、一鍵更新也拿不到新版。並在 `CHANGELOG.md` 最上面加一節。
只改 Mac 端時**不要**動 `VERSION`：手機會提示更新，下載到的腳本版本號卻沒變，就會一直提示。Mac 端靠使用者 `git pull` 後重跑 `bash install.sh` 更新。

## 使用者想改版面時

版面在 `ios/AI Token 用量.js`，每頁一個函式（`usagePage`…`costPage`、`codexLimitsPage`、`antigravityLimitsPage`、`antigravityCostPage`，鎖定畫面是 `lockPage`）；大尺寸用 `BIG` 與 `S(小, 大)` 切換字級。
Claude、Codex、Antigravity 三個用量頁共用 `usageLayout`，三個額度頁共用 `limitsLayout`，Claude、Antigravity 兩個費用頁共用 `costLayout`（各頁函式只整理資料），改一頁的版面共用頁一起變。
改完先用上面的預覽器給使用者看，確認後再部署。

部署：把 `.js` 複製到 `~/Library/Mobile Documents/iCloud~dk~simonbs~Scriptable/Documents/` 與 `~/.ai-usage-widget/`，
請使用者在 Scriptable 執行一次。內容寬度不要超過 `contentWidth(family)`，否則左右兩邊會被邊框切掉。
