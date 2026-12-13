# 更新紀錄

## 2026.12.14（Mac 端：Claude 額度跟上新版 CLI 輸出）

- **Claude 額度解析支援視窗進度欄位（`mac/limits.go`、`mac/limits_test.go`）**：Claude Code 2.1.346 的 `/usage` 在 `% used` 與 `· resets` 之間多印一段視窗進度（例：`Current session: 3% used · 1h 35m of 5h · resets Dec 14 at 3:40am (Asia/Taipei)`、`· day 2 of 7`），舊的比對規則因此一筆都讀不到，自 12/11 起 `export.log` 每次都寫 `plan_limits: no limits in /usage output`，手機額度頁顯示「這次沒讀到」。現在中間那段可有可無，舊格式照常解析；只改 Mac 端，iPhone 腳本與 `VERSION` 不變，更新請 `git pull` 後重跑 `bash install.sh`。
- **驗證**：以 2.1.346 實際輸出寫的 `TestParseUsageWithWindowProgress` 修正前失敗（`want 3 limits, got 0`）、修正後通過，舊格式的 `TestParseUsageAndResetTime` 照常通過；把中間段改成貪婪比對時舊格式測試會失敗（`5 小時: want 2026-11-30T17:40+08:00, got <nil>`），確認測試抓得到。`cd mac && go test -race -count=1 ./...`、`bash mac/build.sh`／`bash mac/build.sh --check` 與 `node tools/check_contracts.mjs` 全數通過；本機重跑 `bash install.sh` 後背景匯出寫出 Claude 5 小時 4%、每週 1%，重置時間與 CLI 一致，`bash doctor.sh` 結束碼 0；`git diff --exit-code ios/ VERSION` 確認未改動 iPhone 腳本與版本號。

## 2026.12.9（釐清累計範圍與連用天數、跨午夜連用修正）

- **Mac 端匯出帳本涵蓋範圍與跨午夜連用天數（`mac/summary.go`、`mac/antigravity.go`、`mac/export_test.go`、`mac/antigravity_test.go`）**：
  - `summary` 與 `antigravity` 新增 `active_days`（帳本中實際有消耗的總天數）與 `since`（帳本最早有紀錄的日期 `YYYY-MM-DD`，無紀錄時省略），由共用的 `ledgerSpan()` 計算並同步更新 `full`／`fallback` golden fixture。
  - 抽出共用的 `currentStreak()` 計算 Claude 與 Antigravity 的連續使用天數：今天尚未有紀錄時沿用截至昨天的連續天數，昨天也沒用才歸零，不再一過午夜就歸零。
- **iPhone 小工具與 App 內總覽／明細釐清累計口徑（`ios/AI Token 用量.js`、`VERSION`、`tools/preview/sample.json`、`tools/test_widget.mjs`、`README.md`）**：
  - 中／大尺寸「累計」卡片副標改顯示實際涵蓋範圍：Claude 與 Antigravity 顯示本機帳本的天數與起算日（例如 `54 天・8/28 起`，跨年顯示 `YY/M 起`，舊版 Mac 資料則從熱力圖推估或退回「本機帳本」），Codex 顯示「全帳號統計」；App 內明細「累計與紀錄」列同步顯示該涵蓋範圍。
  - 「連續 N 天」正名為「連用 N 天」並移出「累計」卡片：大尺寸於半年熱力圖上方新增「半年紀錄」標題列，右側顯示 `連用 N 天・最長 M 天`；小尺寸底部與無額度頁尾同步改為 `連用 N 天`；調整大尺寸圖表高度（`chart(40)`）與間距確保窄螢幕不溢出，並重截同步全部 34 張 README 模擬圖。
- **驗證**：`cd mac && go vet ./... && go test -race -count=1 ./...` 與 `bash mac/build.sh`／`bash mac/build.sh --check`、`node --check --input-type=module < "ios/AI Token 用量.js"`、`node tools/test_widget.mjs`（22/22）、`node tools/check_contracts.mjs`（6/6）與 `node tools/verify_preview.mjs --shots`（32 組環境檢查與 34 張模擬圖全數 `overs=0`）全數通過。

## 2026.12.1.3（App 總覽明細、快取過時與耗盡預警、全量模擬圖同步）

- **Scriptable App 內跨家總覽與明細頁（`ios/AI Token 用量.js`、`VERSION`）**：
  - 將原本直接進入設定頁的 App 入口重構為 `appPage` 多分頁介面（主腳本預設打開「總覽」，各頁腳本依工具直接開啟「Claude」、「Codex」或「Agy」分頁），並保留頂部導覽列切換「設定」與全部 9 頁尺寸／鎖定畫面預覽（預覽後於 `finally` 還原 `BASE_COLORS`，避免夜間／暖橘主題污染 App 表格）。
  - **總覽頁**：並排呈現各模型組即時額度、單一工具快取過時標記、超標耗盡預警、近 30 天用量與 Claude＋Antigravity 合計估價、原地重新讀取 iCloud `ai-usage.json`，以及新版更新橫幅。
  - **各家明細頁**：完整顯示 `ai-usage.json` 既有欄位，包含 Claude 與 Antigravity 的未快取輸入／輸出／快取寫入／快取讀取與回覆數明細、前 5 名模型費用與占比、近 6 個月費用歷史、Antigravity 近 30 天各模型 token 排行，以及 Codex 帳號近 7 天每日紀錄與近 6 個月彙整。
- **單一工具快取過時標示、消耗耗盡預警與每週高用量通知（`ios/AI Token 用量.js`、`tools/preview/index.html`、`tools/test_widget.mjs`）**：
  - 新增 `limitCacheAgeMin`／`limitCacheMins` 依各視窗 `x.at` 與 `d.generated` 的差值判斷單一工具是否沿用 `last-good` 舊快取（`>= 10` 分鐘）：於「各家」小／中／大尺寸只針對過時工具標示「舊」／「快取」／「快取 N 分前」，並於「Claude／Codex／Antigravity 額度」標題列改以橘色顯示真實快取時間，其餘工具維持正常時間。
  - 新增 `depleteText` 與 `hottestPace` 推估額度在重置前用完的剩餘時間（「即將用完」／「約 N 分用完」／「約 X 天 Y 小時用完」／「已達上限」），顯示於「額度」大尺寸速度卡及「各家」小／中／大尺寸警示列；`sideEffects` 同步補強 5 小時推播內文並新增 `notifyWeeklyHigh`（每週高用量推播開關與去重紀錄）。
  - 預覽器支援 `&cache_stale=1` 模擬過時 `x.at` 壓力測試，無頭檢查與 `tools/test_widget.mjs` 補齊 21 項測試驗證。
- **全量 README 模擬圖一鍵同步（`tools/verify_preview.mjs`、`docs/images/widgets/`、`README.md`、`CLAUDE.md`）**：
  - 擴充 `node tools/verify_preview.mjs --shots` 一口氣產生並驗證全部 34 張 `docs/images/widgets/*.png`（9 頁 × 3 尺寸、4 張夜空／暖橘主題圖與 3 張鎖定畫面圖），補齊先前停留在 11/29 舊版的 `6-limits-*`、`10-theme-*`、`11-theme-*`、`13-cost-*` 並更新文件。
- **驗證**：`cd mac && go vet ./... && go test -race -count=1 ./...` 與 `bash mac/build.sh --check`、`node --check --input-type=module < "ios/AI Token 用量.js"`、`node tools/test_widget.mjs`（21/21）、`node tools/check_contracts.mjs`（6/6）與 `node tools/verify_preview.mjs`（32 組全螢幕／主題／`cache_stale=1`／鎖定畫面全數 `overs=0`）全數通過。

## 2026.12.1.2（雙端穩定性、計價與跨檔案契約閘門）

- **Mac 端解析、計價、寫入耐用度與 CLI 修正（`mac/`）**：
  - `mac/limits.go` 改用 `cliCommand` 執行 `claude -p /usage` 以繼承 fnm／Homebrew `PATH` 與行程群組清理；支援窄不斷行空白與空格的 `am/pm` 時間（修正 `4 pm` 重置解析為 `null` 的問題）、套用括號時區換算並補齊 1 月 1 日回看 12 月 31 日的跨年退位。
  - `mac/export.go`、`mac/cache.go`、`mac/scancache.go`、`mac/prices.go` 新增 `export.lock` 單一實例鎖與 `writeAtomic` 暫存檔原子改名，避免背景與手動重疊寫壞 CSV 帳本，並維持 `export.log` 原地截斷不遺失 launchd 開檔控制代碼。
  - `mac/prices.go`、`mac/summary.go` 與 `mac/others.go` 新增 Claude 日期與 `[1m]` 後綴正規化、各模型獨立長提示門檻、Gemini 內建快取寫入改為 `1x` 與多筆 `starting <Date>` 日期排序；Claude 各月份費用優先採用逐筆 `rowCosts` 與近 30 天對齊；限幅 `otherLimit`（`0..100%`）與負數 Codex token。
  - `mac/status.go` 與 `mac/check.go` 將 TTY 清畫面與 `NO_COLOR=1` 分離（無色 `--watch` 仍原地刷新），將 `windowHours` 涵蓋 `每週 <模型>`、以 `x.at` 基準與 2% 暖機期計算 `pacePercent`，並在 `status`（`（快取 N 分鐘前）`／`cached_minutes`）與 `check` 揭露沿用 `last-good.json` 的舊額度；`titlePlan` 改為 rune 安全大寫。
- **iPhone 小工具修正（`ios/AI Token 用量.js`、`VERSION`）**：
  - `loadJSON` 於讀取設定與狀態前先呼叫 `downloadFileFromiCloud`，當 iCloud 暫時逐出狀態檔而讀不到內容時不再以 `{}` 覆寫 `ai-usage-state.json`；`sideEffects` 在 `resets` 為空時改依每日鍵去重、擋掉過期行事曆事件，並於模型池消失或關閉重置通知時清除殘留的待送通知。
  - 修正 `night`／`warm` 搭配 `transparent` 的背景衝突；統一使用 `SETTINGS.highAt` 判斷紅燈；修正剩餘不到 1 分顯示為「已重置」、整點出現「0 分」、已重置仍印過去時間、空 `limits` 誤用舊資料提示、「Codex 費用」誤導向 Claude 費用、缺少 `today`／空陣列崩潰、`< $1` 顯示為 `$0`、舊版 Claude 與 GPT 模型名稱、暗色／夜空圖表標籤對比度、價格更新失敗標記與 `poolRow` 視窗標籤（`5 小時`／`每週`）靠右對齊；手動檢查更新與頁面對應腳本更新改以 `Alert` 回報明確結果。
- **預覽器、安裝健檢、契約測試與 CI（`tools/`、`install.sh`、`doctor.sh`、`.github/workflows/ci.yml`）**：
  - `tools/preview/index.html` 與 `tools/verify_preview.mjs` 補齊 `WIDGET_WIDTHS.phone` 全部 13 款手機尺寸、修正 CSS `[t, r, b, l]` 內距順序與漸層色標位置、將溢出檢查移至 `document.fonts.ready` 與二次縮字之後，並攔截 CDP 執行期錯誤、斷言小工具數量及驗證 `transparent` 組合。
  - `install.sh` 在重寫 LaunchAgent plist 時保留既有 `EnvironmentVariables`、以 XML 跳脫路徑並補齊 `gemini-prices.json` 遷移；`doctor.sh` 拒絕未知旗標、支援 `--help`、允許只有 Codex／Antigravity 或既有帳本的 Mac，並讓 `--wait` 等到新匯出實際新鮮後才結束。
  - 新增零外部相依的 `tools/check_contracts.mjs` 驗證 `VERSION`、頁面清單、13 款手機寬度、`cliDirs`（5 條路徑）、Shell 語法與隔離 `HOME` 生命週期測試，並新增 `.github/workflows/ci.yml` 在 `macos-latest` 自動執行全套檢查。
- **驗證**：`cd mac && go vet ./... && go test -race -cover -count=1 ./...`（語句覆蓋率 `89.8%`，含新增 `mac/limits_test.go`、`mac/check_test.go`、`mac/main_test.go` 及更新後 `full` golden fixture）與 `bash mac/build.sh --check`（universal 執行檔 `7.2M`）通過；`node --check --input-type=module < "ios/AI Token 用量.js"`、`node tools/test_widget.mjs`（16/16）、`node tools/check_contracts.mjs`（6/6）與 `node tools/verify_preview.mjs`（30/30，全部 `overs=0`）全數通過。

## 2026.12.1.1（Mac 端掃描快取與終端機最佳化）

- **逐字稿增量掃描快取（`mac/scancache.go`、`mac/export.go`、`mac/antigravity.go`）**：在執行檔旁以 `scan-cache.gob` 依 `(path, size, mtime)` 快取每個 Claude 與 Antigravity 逐字稿檔案的已解析回覆；未變動的歷史對話檔直接重播快取、不重讀磁碟與 JSON，仍完整執行跨檔去重（含 `/fork`）、90／30 天視窗過濾與單則回覆長提示計價，沒有變動時不重寫快取檔，檔案刪除或毀損時自動清理／重建。
- **`export.log` 自動限流（`mac/export.go`）**：每次 `export` 開始時若執行檔旁的 `export.log` 超過 256 KB，原地保留最新 128 KB 的完整行尾，避免長期背景執行無限膨脹。
- **終端機 `status` 中文對齊與 `--watch` 自動刷新（`mac/status.go`、`mac/main.go`）**：加入東亞全形字元顯示寬度計算（`displayWidth`／`padRight`），讓「方案額度」標籤及「用量與估價」各欄（「Claude」「Codex」「Antigravity」「合計」）在終端機整齊對齊；新增 `-w`／`--watch [SEC]`（預設 5 秒，支援 `Ctrl-C` 結束）。
- **實測效能與驗證**：在 10 核心 Mac（`load averages: 1.67 1.70 1.72`）針對本機真實唯讀逐字稿（Claude 274 檔＋Antigravity 24 檔，約 1.05 GB、19,374 則回覆）交替實測 5 輪冷／暖掃描：冷掃描中位數 `804.4 ms`（範圍 `801.3..806.6 ms`），暖掃描命中率 274／24 全部命中、中位數 `9.0 ms`（範圍 `8.9..9.4 ms`、快取檔 `2,201,194` bytes），掃描階段加速 `89.3x` 且每輪回覆數、Claude 費用與 Antigravity 用量完全一致（冷掃描受限於單執行緒讀取與 JSON 解碼 1.05 GB；暖掃描受限於 `gob` 解碼與 298 個 `stat`）。`cd mac && go test -race -count=1 ./...`（含 `TestScanCacheParityAndInvalidation`、`TestTrimLogFile`、`TestDisplayWidthAndAlignment`、`TestRunStatusWatch` 與既有 golden test 零差異）、`bash mac/build.sh --check`、`bash -n install.sh doctor.sh uninstall.sh`、`node --check --input-type=module < "ios/AI Token 用量.js"` 與 `node tools/test_widget.mjs`（10/10）全數通過；實測 `./mac/ai-usage-widget status` 與 `status tools/preview/sample.json` 對齊正確；`git diff --exit-code ios/ VERSION` 確認未改動 iPhone 腳本與版本號。

## 2026.12.1（Mac 端與驗證工具）

- **短暫查詢失敗時保留上一筆有效額度與 Codex 統計（`mac/cache.go`）**：`export` 結束後將最近一次成功的 `limits`、`others` 各工具額度與 `codex` 用量寫入執行檔旁的 `last-good.json`；若 Mac 剛喚醒或網路暫時中斷導致單一 CLI 查詢失敗，60 分鐘內沿用該工具上次有效快照與原始時間戳，超過 60 分鐘或已移除該 CLI 時不沿用。
- **Claude 近 30 天費用補齊帳本退回機制（`mac/export.go`、`mac/summary.go`）**：改為以每列 `rowKey` 暫存近 30 天逐字稿的精算金額（保留 Haiku 長提示門檻與 5m／1h 快取寫入費率），若 30 天內某日逐字稿已被清理或帳本數值較大，改用 `usage-daily.csv` 帳本與近 30 天 1 小時快取比例補算 `cost_usd`、`cost_nocache_usd`、`costs.daily` 與 `costs.models`，與 `costs.months` 及 Antigravity 一致。
- **健檢補強（`doctor.sh`、`mac/check.go`）**：`doctor.sh --pre` 補齊 `codex` 與 `agy` CLI 路徑檢查；安裝後若 `~/.ai-usage-widget/ai-usage-widget` 與 repo 的 `mac/ai-usage-widget` 不一致，顯示 `[--]` 提醒重跑 `bash install.sh`；`check` 若讀到 `costs.prices.error` 或 `antigravity.costs.prices.error` 亦會印出 `[--]` 警告與目前使用的牌價來源。
- **終端機 `status` 與路徑捷徑（`install.sh`、`uninstall.sh`、`mac/status.go`）**：`install.sh` 會在 `~/.local/bin` 存在時自動建立 `ai-usage-widget` symlink（`uninstall.sh` 同步移除）；`status` 新增 `-p`／`--provider` 篩選（`claude`／`codex`／`antigravity`），未篩選且有費用資料時在明細末行與 `--json`（`total_cost_usd`、`total_cache_saved_usd`）加入近 30 天合計估價。
- **預覽器深色模式與無頭 Chrome 驗證工具（`tools/preview/index.html`、`tools/verify_preview.mjs`）**：預覽器新增 `&dark=1` 切換 `Color.dynamic` 的深色色票；新增零外部相依的 `tools/verify_preview.mjs`，內建靜態伺服器與 CDP 控制，一口氣檢查 5 種螢幕、淺色／深色、暖橘／夜空主題與即時時鐘的版面溢出（`overs=0`），加 `--shots` 可重截鎖定畫面模擬圖。
- **驗證**：`cd mac && go test -race -count=1 ./...`（含新增 `TestApplyLastGoodCacheLifecycle`、`TestClaudeLast30CostLedgerFallback`、`TestCheckPriceErrors`、`TestRunStatusProviderFiltersAndTotals` 與更新後的 `full` golden fixture）及 `bash mac/build.sh --check` 全數通過；`bash -n install.sh doctor.sh uninstall.sh` 通過；在隔離 `HOME` 實測 `install.sh` 二次冪等安裝、建立與保留非 symlink 檔案及 `uninstall.sh` 移除 symlink 通過；`node --check --input-type=module < "ios/AI Token 用量.js"` 與 `node tools/test_widget.mjs`（10/10）通過；`node tools/verify_preview.mjs` 通過全部 22 組無頭 Chrome 檢查（每組 `overs=0`）；實測 `./mac/ai-usage-widget status`、`status -p claude --compact`、`status -p agy --json` 與 `bash doctor.sh` 皆正常運作；`git diff --exit-code ios/ VERSION` 確認未改動 iPhone 腳本與版本號。

## 2026.11.30.14

- **鎖定畫面、Siri 與推播通知全面支援各家工具**：
  - **鎖定畫面（`lockPage`）**：選主腳本「AI Token 用量」（各家）且有多家額度時，單行顯示各家 5 小時摘要（`Claude …・Codex …・Agy …`）、圓形顯示最高用量圓環、長方形並排列出最多 3 家 5 小時／每週百分比與最近倒數；改選「AI Token 用量・Claude／Codex／Antigravity」則只顯示對應工具。只有 Claude 時維持原本的單一 Claude 版面。設定頁鎖定畫面預覽可切換「各家／Claude／Codex／Agy」。
  - **Siri 語音摘要（`spokenSummary`）**：依捷徑或 Script 名稱讀出各家或指定工具的額度與重置時間（多模型池時略過未使用的 Antigravity 次要組，只有 Claude 時維持原句式）。
  - **通知、提醒事項與行事曆（`sideEffects`）**：依 `planPools()` 為 Claude、ChatGPT 與 Antigravity 各模型池分別排定重置通知、5 小時高用量通知、每週提醒事項與行事曆重置事件，並自動遷移舊版 `MEMO.highFor`／`reminderFor`／`eventFor` 紀錄避免重複推播。
- **Mac 終端機新增唯讀狀態命令 `ai-usage-widget status`**：
  - `mac/status.go` 新增 `status [--compact] [--json] [FILE]` 子命令（預設唯讀 iCloud 的 `ai-usage.json`，不寫檔也不呼叫各家 CLI），支援 ANSI 進度條、已過期重置歸零（顯示「已重置」）、`>= 100%` 速度警告、`> 90` 分鐘過時提醒、`--compact` 單行摘要與 `--json` 結構化輸出。
- **Mac 端並行查詢與 Antigravity 長提示定價修正**：
  - `mac/export.go` 與 `mac/others.go` 使用 `sync.WaitGroup` 並行執行 `claude -p /usage`、`codex app-server` 與 `agy -p /usage`，各自寫入獨立結果後依固定順序彙整，不共享可變狀態。
  - `mac/prices.go` 與 `mac/antigravity.go` 改為在掃描 `PLANNER_RESPONSE` 時依每則回覆的 `input + cache_read` token 數計價（支援 `gemini-3.1-pro-preview` 等 `> 200k` 長提示價，以及 Antigravity 內帶階級後綴的 Claude 模型查表），對話被清理後仍由 `antigravity-daily.csv` 帳本退回基本費率估算。
- **小工具修正與自動化測試工具**：
  - 修正 `applyTheme()` 在設定頁切換主題時直接修改全域 `C` 而未還原 `BASE_COLORS` 的問題；修正 `costLayout` 快取省下金額出現負數（改以 `Math.max(0, ...)` 夾限）、`othersPage` 小尺寸首列索引保護與 Antigravity 缺資料提示文字。
  - 新增零外部相依的 `tools/test_widget.mjs` 沙盒行為測試（覆蓋路由、缺資料、主題切換、負快取夾限、多工具鎖定畫面／Siri／通知去重、`nextRefresh` 與設定頁）；`tools/preview/index.html` 的 `&lock=1` 預設改畫「各家、Claude、Codex、Antigravity」4 組鎖定畫面，並更新 `docs/images/widgets/8-lock-*.png`、`README.md` 與 `CLAUDE.md`。
- **驗證**：`cd mac && go test -race -count=1 ./...`（含 `TestExport`、`TestExportAntigravityLongPromptAndTieredClaude`、`TestLookupAgyPrice`、`TestRunStatusModesAndEdgeCases`、`TestRunStatusOnSampleFixture`）與 `bash mac/build.sh --check` 全數通過，golden test 無差異。`node --check --input-type=module < "ios/AI Token 用量.js"` 與 `node tools/test_widget.mjs`（10/10）全數通過。無頭 Chrome 預覽（`tools/preview/index.html`）於 `320x568`、`375x667`、`375x812`、`402x874`、`466x678`（固定時鐘）及 `320x568`、`402x874`（即時時鐘）驗證 27 個主畫面小工具與 12 個鎖定畫面小工具皆為 `title=done`、`overs=0`，並檢視 3 張新截圖 `8-lock-circular.png`、`8-lock-rectangular.png`、`8-lock-inline.png`。實測 `./mac/ai-usage-widget status`、`--compact` 與 `--json` 於 `tools/preview/sample.json` 及本機 iCloud `ai-usage.json` 皆正常輸出且結束碼為 0。

## 2026.11.30.13

- **新增「Codex 額度」與「Antigravity 額度」兩個獨立額度頁**：比照「Claude 額度」頁顯示 5 小時與每週額度圓環儀表、即時倒數到重置、大尺寸照目前速度重置前的推估百分比，並於未使用的視窗顯示「未使用」（取代空白時間）。
- **三個額度頁共用 `limitsLayout`**：`ios/AI Token 用量.js` 將 `limitsPage` 抽為共用的 `limitsLayout`，`Claude 額度`（`limitsPage`）、`Codex 額度`（`codexLimitsPage`，標題帶入方案等級如 `Plus`）與 `Antigravity 額度`（`antigravityLimitsPage`，主區呈現用得最多的一組模型並於小／中／大三種尺寸下方同步列出其餘模型組額度）皆共用同一版面；新增 `windowHours()`（支援自訂小時／天數視窗的速度計算）、`limitResetShort()` 與 `poolSummaryRow()`；`nextRefresh()` 一併納入 `others` 裡的 Codex 與 Antigravity 重置時間，並於極窄小工具（`320×568`）微調圓環上限避免即時倒數溢出。
- **Mac 匯出腳本與文件**：`mac/export.go` 的 `pages` 清單加入 `Codex 額度` 與 `Antigravity 額度`，自動匯出 8 份頁面腳本並更新 golden test；預覽器（`tools/preview/index.html`）預設頁數擴充為 9 頁；補齊 `docs/images/widgets/18-codex-limits-*.png` 與 `19-antigravity-limits-*.png` 6 張模擬圖並更新 `README.md` 與 `CLAUDE.md`。
- **驗證**：`cd mac && go test -count=1 ./...`（含更新 golden fixture 與 `TestSkipPages` 9 頁預期腳本；`ai-usage.json` 與 `.csv` 零差異）、`bash mac/build.sh` 與 `bash mac/build.sh --check` 全數通過。`node --check --input-type=module < "ios/AI Token 用量.js"` 通過；Node 腳本比對重構前後 `HEAD` 在既有 7 頁 × 3 尺寸、尺規、鎖定畫面、主題、缺資料提示與 Siri 共 74 組情境零差異，另實測 11 組 `pickPage` 路由、自訂視窗天數／小時速度計算、Antigravity 多模型池與缺資料提示、`nextRefresh` 排程及設定頁 9 頁清單皆通過。無頭 Chrome 預覽 9 頁 × 3 尺寸（27 個小工具）在 `320x568`、`375x667`、`375x812`、`402x874`、`466x678`（固定時鐘）與 `320x568`、`402x874`（即時時鐘）、鎖定畫面 3 個小工具及多模型池壓力測試資料全數 `title=done`、`over=0`、`cap_warn=0`，並檢視 6 張新截圖確認字體與版面完整無裁切。

## 2026.11.30.12

- **新增「Antigravity 費用」頁**：比照「Claude 費用」頁，依本機 `agy` CLI 對話逐字稿與 `antigravity-daily.csv` 帳本估算近 30 天、每日、各模型（扣除 `-xhigh`、`-high`、`-tiered` 等推論等級後綴後比對）與各月份的等值 API 費用，並與設定頁切換的 Google AI Pro $20／AI Ultra $250 月費比較倍數（預設 $20；Codex 因 `account/usage/read` 僅提供每日總 token 而維持只顯示用量與額度）。
- **Gemini 官方牌價自動更新**：`mac/prices.go` 抽出共用的 `loadCachedPrices` 與 `fetchURL`，每天最多讀一次 Google Gemini API 官方定價頁（`https://ai.google.dev/gemini-api/docs/pricing.md.txt`）寫入執行檔旁的 `gemini-prices.json`（失敗改每小時重試，離線或失敗時沿用上次快取或內建 `builtinGeminiPrices`；Antigravity 不存在時不抓檔也不建快取）；支援解析預告調價日期（`starting <Date>`）與 `> 200k` 提示門檻，在 Antigravity 裡選用 Claude 模型時會退回 Anthropic 牌價表比對。
- **iPhone 端共用版面與設定**：`ios/AI Token 用量.js` 將 `costPage` 抽為共用的 `costLayout`，新增 `antigravityCostPage`、`DEFAULTS.agyPlanUSD` 與設定頁方案切換列，並擴充 `modelName` 與 `rankBars` 支援 Gemini 模型名稱、較寬的模型欄位（132pt）與主題強調色；預覽器預設頁同步增為 7 頁，並補上 README 模擬圖與說明。
- **驗證**：`cd mac && go test -count=1 ./...`（含 `TestParseGeminiPrices`、`TestNormalizeGeminiModel`、`TestSummarizeAntigravityCosts`、`TestExportAntigravityPresence`、`TestExportAntigravityScanningAndLedger`、`TestSkipPages` 與 golden test `full`／`fallback`）、`bash mac/build.sh` 與 `bash mac/build.sh --check` 全數通過。實測 `parseGeminiPrices` 直接解析即時官方頁面 `https://ai.google.dev/gemini-api/docs/pricing.md.txt`，成功讀出 14 個 Gemini 模型與 2 個長提示價。`node --check --input-type=module < "ios/AI Token 用量.js"` 通過，Node 基準腳本比對既有 38 組情境（含「Claude 費用」）widget 樹與 `DrawContext` 繪圖指令差異為 0 行，並實測 `Antigravity 費用` 路由、缺資料／舊版欄位提示與設定頁 7 頁清單。無頭 Chrome 預覽 7 頁 × 3 尺寸在 `320x568`、`375x667`、`375x812`、`402x874`、`466x678` 各 21 個小工具與鎖定畫面 3 個小工具全數 `title=done`、`over=0`，並檢視 3 張模擬圖確認模型名稱完整無裁切。

## 2026.11.30.11

- **精簡為實用 6 頁（五個核心頁加「Claude 費用」）**：保留「各家」、「Claude」、「Claude 額度」、「Claude 費用」、「Codex」、「Antigravity」，移除「Claude 趣味」、「Claude 花絮」、「Claude 日曆」、「Claude 洞察」與「Claude 速度」5 個次要統計頁（其餘未變，鎖定畫面、Siri 語音摘要、設定頁與 API 牌價功能皆完整保留）。
- iPhone 端：`ios/AI Token 用量.js` 移除上述 5 頁函式與專用繪圖／格式化輔助函式，設定頁預覽與預覽器預設值同步改為 6 頁（總行數從 1,452 降為 1,166 行）；原本寫在 Parameter 的舊頁名不再指向已刪除的頁面（`Claude 趣味` 等含 `Claude` 者對應到「Claude」用量頁，其餘退回「各家」）。
- Mac 端：`mac/export.go`、`mac/summary.go` 移除不再使用的逐字稿解析（工具呼叫、專案資料夾名稱、權限決定、思考時間、壓縮、中斷與回覆速度時間戳）與 16 個 `ai-usage.json` 輸出欄位，不再讀取或寫入專案資料夾名稱至 iCloud；`retiredPages` 加入這 5 個舊頁名，下次匯出時自動清除 iCloud 裡多餘的頁面腳本複本。全部原始碼檔案從 4,931 行降為 4,219 行（減少 712 行），並重編 `mac/ai-usage-widget`（6.3M）與清理 `docs/images/widgets/` 下 15 張舊頁面模擬圖、更新 `README.md` 與 `CLAUDE.md`。
- 驗證：`cd mac && go test -count=1 ./...` 與 `bash mac/build.sh --check` 全數通過。比對重構前後 `full` 與 `fallback` golden test 的 18 個保留 JSON 欄位與 `.csv` 帳本，數值與位元組差異為 0，且 `full/want/widget/` 產出 6 份預期腳本。`node --check --input-type=module < "ios/AI Token 用量.js"` 通過，以 Node 腳本驗證保留 6 頁 × 3 尺寸、尺規、鎖定畫面、主題、缺資料提示與 Siri 共 38 組情境的 widget 樹與 `DrawContext` 繪圖指令差異為 0 行，App 設定頁預覽確認列出 6 頁。無頭 Chrome 預覽預設 6 頁在 `402x874`、`466x678`、`375x812` 各 18 個小工具與鎖定畫面 3 個小工具全數 `title=done`、`over=0`。

## 2026.11.30.10

- **精簡 Go 與 iPhone 腳本的重複程式碼（功能與介面不變）**：三個受影響的原始碼檔案合計減少 112 行（2,066 → 1,954 行），`ai-usage.json` 格式與所有小工具畫面完全不變。
- Mac 端（`mac/summary.go`、`mac/antigravity.go`）：抽出 `dayAgo`、`rangeTotals`、`topCounts`、`calendarSeries`、`bestStreak` 五個共用函式，消滅 Claude 與 Antigravity 彙整邏輯的重複實作，共減少 20 行；`mac/ai-usage-widget` 同步重編。
- iPhone 端（`ios/AI Token 用量.js`）：移除 `morePage` 的 `wk`、`weekend` 與 `insightPage` 的 `turns` 三個未使用變數；將日期格式器收進 `fmtDate` 與 `hhmm`，圓角矩形繪製收進 `fillRoundRect`，合併 `bars` 與 `labeledBars`、合併 `ring` 與 `monoRing`，以 `progress` 取代 `lockPage` 內嵌進度條，以 `notice` 統一缺資料與未安裝提示，並讓四個大尺寸雙格區塊與更新對話框改用既有的 `tiles` 與 `info`，共減少 92 行。
- 驗證：`cd mac && go test ./...`（含全部單元測試與 golden test `full`、`fallback`，未更新 golden fixture）、`bash mac/build.sh` 與 `bash mac/build.sh --check` 全部通過。`node --check --input-type=module < "ios/AI Token 用量.js"` 通過。以 Node 腳本比對重構前後 `ios/AI Token 用量.js` 在 54 組情境（11 頁 × 3 尺寸、尺規 3 尺寸、鎖定畫面 3 尺寸含無額度情境、3 種主題、缺資料與過時提示、Siri、App 設定頁）的 widget 樹與 `DrawContext` 繪圖指令，差異 0 行。無頭 Chrome 預覽 `402x874`、`466x678`、`375x812` 各 33 個小工具與鎖定畫面 3 個小工具全數 `title=done`、`over=0`。

## 2026.11.30.9

- **「Claude 洞察」大尺寸不再超出**：「子代理用的模型」最多列 3 個（原本 4 個）、每列矮 2pt，下方四格的數字從 18pt 改 16pt，區塊間距也縮小一點。原本在 375×667（iPhone SE 2/3、8）超出 4px、320×568 超出 8px；在 iPhone Duo 摺起來（340×340）雖然沒標紅框，區塊之間的間距其實被擠掉了，方塊黏在一起。
- 驗證：`node --check --input-type=module` 通過。預覽器在 `320x568`、`375x667`、`402x874`、`466x678` 畫 11 頁 × 3 尺寸，全部沒有紅框。另外把預覽器改成不准壓扁方塊列（較嚴格、只在本機試，沒有 commit）再量：「Claude 洞察」大尺寸在 `375x812` 以上與 `466x678` 都放得下、間距正常，`375x667` 還差 10px、`320x568` 差 22px（實機會縮小文字，預期吸收得了）。README 的洞察大尺寸模擬圖重新截，像素尺寸與原圖相同。

## 2026.11.30.8

- **小尺寸標題不再被截掉**：小尺寸右上角改寫資料產生的時刻（例如「16:41」），不再寫「4 分鐘前」，空出來的寬度讓「Antigravity」與「Claude 趣味」等標題用原本的 12pt 完整顯示。超過 90 分鐘沒更新一樣變橘色；中、大尺寸照舊寫「幾分鐘前」。
- 預覽器：判斷文字要不要縮小時的容許誤差從 0.5px 改成 0.05px。原本「Antigravity」只超出 0.48px，預覽器不縮小，結果畫成「Antigrav…」。
- 驗證：`node --check --input-type=module` 通過。預覽器在 `466x678`、`375x667`、`402x874` 量 11 頁小尺寸標題：`466x678` 與 `402x874` 全部維持 12pt、沒有被截；`375x667` 的「Claude 趣味」等縮到 11.75pt（改之前是 8.75pt），「Antigravity」維持 12pt。全部頁面 × 3 尺寸沒有新的紅框（`375x667` 的「Claude 洞察」大尺寸超出 4px，改之前就有）。README 的 11 張小尺寸模擬圖重新截，像素尺寸與原圖相同。

## 2026.11.30.7

- **「Claude」、「Codex」、「Antigravity」三個用量頁改成同一種版面**：三種尺寸都一樣，只有顏色不同。小尺寸是近 30 天總量、實際使用（Claude、Antigravity）與今天、每日長條圖、累計與連續天數。中、大尺寸是「近 30 天總量」（比前 30 天）、「今天」（快取多少）、「累計」（連續幾天）三格加每日長條圖；大尺寸再加「每日總用量」右側的實際使用與快取占比，以及半年熱力圖。最下面一行是單日最高與這一家方案的 5 小時、每週額度（Claude、ChatGPT、Antigravity 用得最多的那一組），讀不到額度時改寫最長連續天數。
- **Claude 用量頁改看總量**：大數字與長條圖從「實際使用」改成跟另外兩家一樣含快取的總量，長條改用平方根高度，用量特別多的一天不會把其他天壓平；實際使用與快取占比移到副標。頁面上的 5 小時、每週額度列與小尺寸的額度進度條拿掉，改成最下面一行（完整的額度與倒數在「Claude 額度」頁）。大尺寸多了半年熱力圖，跟「Claude 日曆」頁一樣看實際使用。
- **Codex 頁**：第二格改成「最新一天」與日期（取代原本的「統計到 11/25」；統計到 Mac 匯出的當天時寫「今天」），連續天數併進「累計」格，最長連續天數只在讀不到 ChatGPT 額度時出現在最下面一行。
- Mac 端：`ai-usage.json` 新增 `lifetime`（帳本裡每一天的 token 總和，含快取）與 `peak`（單日最高）。Mac 還沒更新時，Claude 頁的累計與單日最高顯示「–」。
- 更新：手機用一鍵更新；Mac 端 `git pull` 後重跑 `bash install.sh`（Claude 頁的累計與單日最高要 Mac 更新後才有）。
- 驗證：golden test 用 `-update` 重寫後，`full` 與 `fallback` 的 `ai-usage.json` 差異只有新增的 `lifetime`、`peak` 兩個欄位，數值（6,541,860／1,102,813 與 293,083／154,300）跟直接加總 `usage-daily.csv` 帳本的結果相同。`go test ./...` 全過，`bash mac/build.sh` 重編、`bash mac/build.sh --check` 通過，`node --check --input-type=module` 通過。無頭 Chrome 預覽 Claude、Codex、Antigravity 3 頁 × 3 尺寸，在 `402x874` 與 `466x678` 各 9 個小工具全數 `title=done`、沒有紅框或「⚠」；另外用示範資料改出的五種舊資料在 `466x678` 跑同樣的檢查也全數通過、沒有出錯：拿掉 `lifetime`、`peak`（Claude 頁的累計與單日最高顯示「–」）、`codex` 與 `antigravity` 為 `null`、`daily` 為空陣列、兩個欄位不存在（顯示「這份資料還沒有這一頁」）。故意拿掉 `antigravity.last30` 時預覽停在 `title=widget preview`，確認這項檢查抓得到出錯。README 的 1、15、16 號模擬圖（各 3 張）與 2、3、6、7、9、12、13 號小尺寸圖用目前的預覽器重截，像素尺寸跟舊圖相同（標題的 ✻ 在預覽器裡是 SF Symbol 的替代圓點）。

## 2026.11.30.6

- **顯示 Claude Code 資料的頁面，名稱都有「Claude」**：「編輯小工具」的 Script 清單裡，Claude 的頁面改名為「AI Token 用量・Claude」（用量）、「Claude 額度」、「Claude 趣味」、「Claude 花絮」（原「更多」，跟頁面標題一致）、「Claude 日曆」、「Claude 洞察」、「Claude 速度」、「Claude 費用」，不會再跟「Codex」、「Antigravity」搞混。小尺寸的標題也改成「Claude 趣味」等（中、大尺寸原本就有）。
- **主腳本「AI Token 用量」改成「各家」頁**：沒填 Parameter 時並排顯示 Claude、ChatGPT（Codex）與 Antigravity 的額度，不再另外放「AI Token 用量・各家」。原本用主腳本看 Claude 用量的小工具，請改選「AI Token 用量・Claude」。
- **舊名的頁面腳本會被刪掉，小工具要重選一次 Script**：Mac 每次匯出都會刪掉「AI Token 用量・趣味／更多／額度／各家／日曆／洞察／速度／費用」，選了這些腳本的小工具會找不到腳本，請長按 →「編輯小工具」重新選。在 Parameter 填過的頁名（趣味、更多、額度、各家、用量…）照樣有效，另外多認得「花絮」與「Claude」。
- 環境變數 `USAGE_WIDGET_SKIP_PAGES` 要改用新頁名（例如 `Claude 費用`）。
- 更新：手機用一鍵更新；Mac 端 `git pull` 後重跑 `bash install.sh`（新的頁面腳本由 Mac 放好，兩邊都要更新）。
- 驗證：`go test ./...` 全過，`TestSkipPages` 改成預先放一份「AI Token 用量・趣味.js」並確認被刪（拿掉刪除條件時這個測試會失敗）；golden test `full` 用 `-update` 重寫後，差異只有 8 份頁面腳本改名（內容逐位元組相同）。`bash mac/build.sh` 重編、`bash mac/build.sh --check` 通過，`node --check --input-type=module` 與 `bash -n install.sh doctor.sh` 通過。用 Node 載入腳本的 `pickPage()` 與 `pageFromName()`，11 個新腳本名與舊 Parameter（趣味、更多、額度、各家、用量、usage）都對到預期頁面，空白對到各家。把新的執行檔複製到暫存資料夾、預先放 8 份舊名腳本後實跑 `export`（暫存 `USAGE_WIDGET_DIR`，exit 0）：舊名全刪、留下主腳本與 10 份新頁面腳本（11 份內容相同），再跑一次腳本檔都沒被重寫。無頭 Chrome 預覽示範資料 11 頁 × 3 尺寸，在 `402x874` 與 `466x678` 各 33 個小工具全數 `title=done`、沒有紅框或「⚠」；小尺寸的「Claude 趣味」等標題：右上角是「N 分鐘前」時，`402x874` 維持 12pt、`466x678` 縮到 10.75pt；資料過時、右上角改顯示日期時會再縮（最小 8.75pt，`466x678`），都沒有超出。README 的小尺寸模擬圖沿用舊圖（標題還是舊頁名）：用無頭 Chrome 重截時 ✻ 與 ↻ 變成圓點、小字變大，跟中、大尺寸的圖不一致。

## 2026.11.30.5

- **專案更名為「AI 用量小工具」（`ai-usage-widget`）並重整說明**：反映已同時支援 Claude Code（`claude`）、OpenAI Codex（`codex`）與 Antigravity（`agy`）三個 CLI。
- Mac 端與資料檔：執行檔、Go 模組、LaunchAgent 與資料夾改為 `mac/ai-usage-widget`、`ai-usage-widget.export`、`~/.ai-usage-widget/`（環境變數 `AI_USAGE_HOME`）與 iCloud `ai-usage.json`；帳本與牌價快取檔名維持 `usage-daily.csv`、`antigravity-daily.csv`、`api-prices.json`。
- iPhone 端：`ios/AI Token 用量.js`（主腳本「AI Token 用量」與 10 份「AI Token 用量・<頁名>.js」）、`ai-usage-settings.json`、`ai-usage-state.json`、`ai-usage-last-good.json`；一鍵更新與版面指向 `rubinette/ai-usage-widget`。各 Claude Code 專屬統計頁仍清楚標示為 Claude 數據。
- 升級遷移：`install.sh` 自動停掉並移除舊版 `claude-usage-widget.*` LaunchAgent、從 `~/.claude/token-usage/` 複製既有的帳本與牌價快取到 `~/.ai-usage-widget/`（保留舊資料夾備份），並將 Scriptable 的 `claude-usage-settings.json` 遷移為 `ai-usage-settings.json`、清除舊版 `Claude Token 用量*.js` 與 `claude-usage*.json`；`uninstall.sh` 與 `doctor.sh` 同步更新。
- 文件重整：改寫 `README.md`、`CLAUDE.md`、`AGENTS.md` 與 `PROMPT.md`，新增工具適用範圍總表與舊版升級步驟。
- 驗證：golden test 重新產生的 `ai-usage.json` 與更名前 `HEAD` 的 `claude-usage.json`（`full`、`fallback`）逐位元組相同且 `.csv` 無差異；`bash mac/build.sh`（`go vet ./...` 與全數 Go 測試）與 `bash mac/build.sh --check` 通過，`node --check --input-type=module` 與 `bash -n` 通過。無頭 Chrome 預覽 11 頁 × 3 尺寸於 `402x874`、`466x678`、`375x812`（各 33 個小工具）與 `402x874` 鎖定畫面（3 個小工具）全數 `title=done` 且 `over=0`。`install.sh` 在隔離暫存 `$HOME` 通過全新安裝、舊版資料與設定檔遷移、二次執行冪等性與未知參數回傳 exit 2 測試，產生的 `ai-usage-widget.export.plist` 通過 `plutil -lint`。以暫存 `USAGE_WIDGET_DIR` 實跑 `ai-usage-widget export` 與 `check`，產出 `ai-usage.json` 與 11 份 `AI Token 用量*.js` 並印出 Claude、ChatGPT（Codex）與 Antigravity 額度及用量（exit 0）。

## 2026.11.30.4

- **精簡為純 CLI 版本**：移除所有 Claude Desktop、ChatGPT Desktop、Antigravity App／IDE、Remote Control、心跳（`heartbeat`）與防睡眠（`keepawake`）相關程式碼與設定。
- Mac 端：刪除 `mac/heartbeat.go` 與 `mac/sessions.go`，移除 `heartbeat` 子命令、`liveSessions()`、`desktopLimits()`、`chatGPTCodex` 與 `apps` 統計，`antigravity.go` 改為只掃描 `~/.gemini/antigravity-cli/brain/`；`findCLI()` 與 `cliCommand()` 改用 `cliDirs()` 納入 `fnm` 預設路徑，讓 `launchd` 環境下的 `codex` CLI 可正常找到 `node`；`usage-daily.csv` 與 `antigravity-daily.csv` 保留 `app` 欄位以相容既有帳本。
- iPhone 端：移除「狀態」頁、「寵物」頁、心跳顯示列、`notifyWaiting` 推播開關、「趣味」頁的「Desktop／CLI」卡片，以及鎖定畫面與 Siri 語音摘要的 session 狀態欄位，主工具保留 11 頁與 10 份頁面腳本。
- 安裝與健檢：`install.sh`、`doctor.sh`、`uninstall.sh` 移除 `--no-keepawake`、`--no-heartbeat`、`--no-desktop-pages` 與 `Claude.app` 檢查，並在升級安裝時自動清除舊版 `heartbeat`／`keepawake` plist、狀態檔與已移除的「狀態」「寵物」頁面腳本。
- 驗證：`bash mac/build.sh`（`go vet ./...` 與全數 Go 測試含 `TestExportAntigravityPresence`、`TestExportAntigravityScanningAndLedger`、`TestExport`、`TestSkipPages`、`TestParseCodexLimits`、`TestParseCodexUsage`、`TestCodexSession`、`TestParseAgyUsage`、`TestCodexUsageEndsByUTC`、`TestFindCLIAndCLICommandFnmPATH`、`TestParsePrices` 全過）與 `bash mac/build.sh --check` 通過，`node --check --input-type=module` 通過。預覽器以無頭 Chrome 驗證 11 頁 × 3 尺寸於 `402x874`、`466x678`、`375x812`（各 33 個小工具）及 `402x874` 鎖定畫面（3 個小工具），全數 `over=0` 且無執行期錯誤。`install.sh` 隔離測試只建立 `claude-usage-widget.export.plist`（`plutil -lint` 通過），傳入 `--no-heartbeat` 回傳 exit 2。這台 Mac 實裝並以 `launchctl kickstart` 觸發匯出後通過 `doctor.sh --wait`（exit 0，印出「近 30 天 16871 次回覆」、「額度：5 小時 38%、每週 40%」、「其他方案額度：ChatGPT 5 小時 3%、每週 16%；Antigravity Gemini 5 小時 72%、每週 20%；Antigravity Claude/GPT 5 小時 0%、每週 0%」、「Codex 用量：近 30 天 3.0 億 token（統計到 11/28）」、「Antigravity 用量：近 30 天 5051 萬 token（實際 449 萬，今天 5051 萬）」），iCloud `claude-usage.json` 不含 `apps`、`live`、`remote_sessions`、`heartbeat` 欄位且 `codex_present=True`、`agy_present=True`，Scriptable 資料夾只保留主腳本與 10 份頁面腳本。

## 2026.11.30.3

- **新頁「Antigravity」**：Antigravity 每天用了多少 token。總用量（未快取輸入＋輸出＋快取讀取）為主，同時標註實際使用與快取明細、今天、累計、連續天數、每日長條圖與半年熱力圖，底部列用量最高的 Antigravity 額度組。
  Script 選「Claude Token 用量・Antigravity」，或在 Parameter 填「Antigravity」或「agy」（原本填 antigravity 會開「各家」頁，現在開這一頁）。
- Antigravity 目前沒有伺服器端每日 token 統計介面，因此從本機 `~/.gemini/{antigravity-cli,antigravity,antigravity-ide}/brain/*/.system_generated/logs/transcript.jsonl` 的 `PLANNER_RESPONSE` 依本地日期彙整，並與執行檔旁的 `antigravity-daily.csv` 帳本合併保留歷史（清理舊對話後紀錄仍在）；只計這台 Mac 的本機對話，不含遠端代理，早期未記錄 token 欄位的舊對話不計。寫進 `claude-usage.json` 的新欄位 `antigravity`。
- `doctor.sh` 多一行「Antigravity 用量」。
- 更新：手機用一鍵更新；Mac 端 `git pull` 後重跑 `bash install.sh`（加上你原本用的選項）。
- 驗證：Go 單元測試涵蓋未安裝時回 `null` 且不建帳本、只有無 token 舊逐字稿時回空陣列且不建帳本、跨 CLI／App／IDE 與子代理掃描、UTC 換日歸入本地日期、`/fork` 去重、超過 64 KB 長行讀取、清理對話後帳本保留與 `check` 輸出；golden test 的 `full` 與 `fallback` 案例新增的只有 `antigravity` 欄位、`antigravity-daily.csv` 與「Antigravity」頁面腳本。
  `mac/build.sh --check` 通過，`node --check --input-type=module` 通過。這台 Mac 由 launchd 實跑並通過 `doctor.sh --wait`（exit 0，印出「近 30 天 2722 萬 token（實際 241 萬，今天 2722 萬）」），與直接掃描至匯出時間點前的逐字稿加總（total 27,217,289、actual 2,406,541、160 則回覆）逐一吻合。預覽器在 402×874、466×678 與 375×812 三種螢幕、五種資料狀態下共 15 組測試皆無紅框（`over=0`）。

## 2026.11.30.2

- **新頁「Codex」**：Codex 每天用了多少 token。近 30 天與前 30 天比較、累計、連續天數、單日最高、每日長條圖，大尺寸另有半年熱力圖。
  Script 選「Claude Token 用量・Codex」，或在 Parameter 填「Codex」（原本填 codex 會開「各家」頁，現在開這一頁）。
- 數字來自 OpenAI 對整個帳號的每日統計（`codex app-server` 的 `account/usage/read`，跟讀額度同一次呼叫），包含別台裝置與雲端的 Codex。
  統計大約晚一到兩天、日期以 UTC 劃分，所以這頁沒有「今天」，會寫統計到哪一天。寫進 `claude-usage.json` 的新欄位 `codex`。
  每日資料最晚算到「UTC 的前天」：暫時沒用 Codex 的日子照實顯示 0，「近 30 天」不會因為沒用而往前挪。
- 不讀本機 `~/.codex/sessions`：結束的對話是 zstd 壓縮檔、只有這台 Mac 的用量（11/10 本機 1,470 萬 token，OpenAI 統計 8,480 萬），
  而且 Codex Desktop 會把 Claude Code 的對話匯入成同樣格式的檔案，照算會重複。
- `doctor.sh` 多一行「Codex 用量」。
- 更新：手機用一鍵更新；Mac 端 `git pull` 後重跑 `bash install.sh`（加上你原本用的選項）。
- 驗證：Go 單元測試涵蓋每日資料的補零與結尾日期（含 UTC 換日）、空的與缺欄位的回覆、錯誤回覆，以及同一次 app-server 連線裡額度或用量其中一個失敗時另一個照樣保留；
  故意改壞結尾日期規則，對應的測試會失敗。golden test 的 `full` 案例替身多回用量，新增的只有 `codex` 欄位與「Codex」頁面腳本。
  這台 Mac 由 launchd 實跑：exit 0，`codex` 有 182 天、統計到 11/28，跟直接向 app-server 查到的 163 天逐日相同；doctor 印出「近 30 天 3.0 億 token」，exit 0。
  多讀用量幾乎不加時間（只讀額度中位數 0.74 秒，加上用量 0.77 秒，各跑五次）。預覽器在 402×874 與 466×678 上三種尺寸、各種資料狀態都沒有紅框；其他頁面與改版前逐像素相同。

## 2026.11.30.1

- **新頁「各家」**：並排顯示 Claude、ChatGPT（Codex）與 Antigravity 的 5 小時與每週額度和重置時間。
  Script 選「Claude Token 用量・各家」，或在 Parameter 填「各家」。小尺寸是一張百分比表，最下面寫用得最多的那一項何時重置；
  中尺寸每家一列；大尺寸每家各列出每個額度的進度條與倒數。Antigravity 依模型分 Gemini、Claude／GPT 兩組。
- Mac 端每次匯出時，用 Codex 與 Antigravity 自己的 CLI 讀額度（`codex app-server` 的 `account/rateLimits/read`、`agy -p /usage`），
  寫進 `claude-usage.json` 的新欄位 `others`。本工具不讀它們的登入資料。Mac 沒有哪一家就不列；有但讀不到時，那一家顯示「這次沒讀到額度」，原因寫在 `export.log`。
  Codex 依序找 `~/.local/bin`、ChatGPT App 內建的那一份、Homebrew。npm 裝的 `codex` 是 node 腳本，背景服務可能找不到 node，所以排在後面。
- `doctor.sh` 多一行「其他方案額度」。
- 預覽器修正：放得下的單行字不再被縮小，多行字不再一律縮到最小。README 的「各家」模擬圖因此和手機一致。
- 更新：手機用一鍵更新；Mac 端 `git pull` 後重跑 `bash install.sh`（加上你原本用的選項）。只更新手機的話，「各家」頁會寫「這份資料還沒有這一頁」，等 Mac 端也更新。
- 驗證：Go 單元測試涵蓋兩家 CLI 輸出的解析（視窗標籤、剩餘與已用的換算、沒用過的組別不給重置時間、錯誤回覆、看不懂的行），
  golden test 的 `full`、`fallback` 兩個案例加上 codex、agy 替身（讀得到、讀不到各一），新增的只有 `others` 欄位與「各家」頁面腳本。
  這台 Mac 實裝後由 launchd 跑匯出：exit 0，`others` 有 ChatGPT Plus（5 小時 7%、每週 15%）與 Antigravity 兩組，doctor 通過（exit 0），
  沒有留下 codex 或 agy 的程序。預覽器在 402×874 與 466×678 兩種螢幕、三種尺寸、各種資料狀態下都沒有紅框；原有十頁的畫面與改版前逐像素相同。

## 2026.11.30（Mac 端改用 Go）

- **Mac 端改寫成 Go，不再需要 Python。** 用量匯出、心跳與 `doctor.sh` 的資料檢查合成一個執行檔 `mac/claude-usage-widget`
  （子命令 `export`、`heartbeat`、`check`），編成 arm64＋Intel 的 universal 檔放在 repo 裡，安裝時直接複製，不必裝 Go。
  `claude-usage.json`、`usage-daily.csv` 帳本、`api-prices.json` 與 `heartbeat.json` 的內容不變，iPhone 腳本不用更新，舊版留下的帳本與快取照樣沿用。
- **第一次安裝會跳出 macOS 授權視窗**：在背景寫 Scriptable 的 iCloud 資料夾，需要允許 `claude-usage-widget` 取用 iCloud 雲碟的檔案（舊版的 Python 早就拿到過這個授權）。
  沒按之前匯出每次卡 2 分鐘後失敗，`export.log` 會說明；按一次之後，重編過的新版也不必再按（macOS 27.2 實測三個不同版本的執行檔）。
- 需要 macOS 13 以上（Go 1.27 的最低需求）。`doctor.sh --pre` 改成檢查 macOS 版本與執行檔，不再檢查 `python3`。
- 定價頁改用系統的 `curl` 下載，執行檔因此小一半（7.7 MB）。
- `install.sh --no-desktop-pages`：不放「狀態」「寵物」的頁面腳本並刪掉已有的（這兩頁的資料來自 Claude Desktop，只用 CLI 時是空的）。
- 修正：`--no-heartbeat` 會一併刪掉最後一筆 `heartbeat.json`。原本會留著，小工具因此一直顯示「心跳停了」。
- `install.sh` 會拿掉執行檔的下載隔離標記（用瀏覽器下載 ZIP 時，macOS 會直接終止沒有公證的執行檔），
  並刪掉舊版複製到 `~/.claude/token-usage/` 的 `export_usage.py`、`heartbeat.py`。更新方式：`git pull` 後重跑 `bash install.sh`。
- 預覽器仍用 `python3 -m http.server`（任何靜態網頁伺服器都可以），背景服務完全不用 Python。
- 維護：改 Go 後執行 `bash mac/build.sh`（vet、測試、重編），把執行檔一起 commit；`bash mac/build.sh --check` 確認執行檔與原始碼同步。
  新增 golden test（`mac/testdata/export/`），固定輸入下的預期輸出由舊的 Python 版產生。
- 驗證：golden test 的兩個案例（`full`、`fallback`，涵蓋去重、帳本合併、速度、session 狀態、額度格式、長提示計價、同分排序）
  的預期輸出由舊的 Python 版產生，Go 版輸出完全相同；同一套比對跑在自己資料的凍結快照上（273 份逐字稿、近 30 天 16,420 則回覆），
  `claude-usage.json`、`usage-daily.csv`、9 份頁面腳本全部相同。心跳、`doctor.sh` 的資料檢查（新、過期、沒有額度三種）、定價頁解析（21 個模型）與 Python 版逐項比對一致。
  launchd 實跑：授權後匯出 6 秒完成、doctor 全部 `[OK]`。編譯可重現（換路徑重編結果相同）。
  唯一刻意的差異：同分時的排序。舊版依 APFS 列目錄的雜湊順序，每台 Mac 可能不同；新版依名稱排序。

## 2026.11.30

- 檢查更新與一鍵更新改從 fork `rubinette/claude-usage-widget` 下載（原本是 `zeuikli/claude-usage-widget`）。
  原作者的新版要先合併進這個 fork 的 `main`，小工具才會提示更新。

## 2026.11.29

- **修正：小工具左右兩邊被邊框切掉**。內容寬度原本用「螢幕寬 × 0.895」推算，這個比例只在 402pt 寬的 iPhone 上量過；
  其他機型算出來的寬度都比小工具實際的寬度多，例如 393pt 的 iPhone 中尺寸多 14pt、430pt 的多 21pt，iPhone Duo 和 iPad 多更多，
  固定寬度的方塊與圖表就超出邊框。現在依 Apple 規格表（iPad 用版面排版時的尺寸）查各機型小工具寬度，
  表上沒有的機型先用不比它寬的最近機型。小尺寸的圖表原本寫死 146pt，也改成依機型計算（402pt iPhone 上同樣超出 5pt）。
- 加入 iPhone Duo（摺起來 466×678、打開 669×951）：從實機截圖量出中、大尺寸都是 340pt 寬，兩種狀態相同；
  小尺寸取中尺寸的高度 158pt。原本的算法把這台的小工具算成 417pt 寬（466 × 0.895），多了 77pt，左右各被切掉一截。
- 新增 Parameter「尺規」：畫一把比小工具寬的白底尺，上方寫出程式看到的螢幕尺寸與尺寸類別，用來量新機型。
  尺不一定剛好置中，寬度取左右讀數的平均；截圖量像素更準。
- 預覽器：補上 `Script.name()`（從腳本名稱選頁面那版之後就跑不起來）；`&screen=寬x高` 換成其他 iPhone 尺寸；
  內容比小工具內寬還寬時也標紅框。
- 驗證：預覽器 10 頁 × 3 尺寸 × 9 種 iPhone 尺寸。修正前 320pt 以外的每個非 402pt 尺寸都有 24–25 個小工具橫向超出，402pt 也有 4 個；
  修正後 375pt 以上全部沒有橫向超出。
## 2026.11.28.1

- **API 牌價自動取得**：Mac 匯出每天最多讀一次官方定價頁 `platform.claude.com/docs/en/about-claude/pricing.md`，
  解析模型價格表（輸入、5 分鐘／1 小時快取寫入、快取讀取、輸出，以實際金額計價，不再用倍數推算），存在 `api-prices.json`。
  讀不到時沿用上次成功的價格（失敗後一小時才重試），從沒成功過才用內建表。`USAGE_WIDGET_PRICE_FETCH=0` 可關閉。
- 依官方規則，Haiku 5.5 提示（輸入＋快取）超過 10 萬 token 的請求改用較高的價格；原本一律用低價，少算了這部分。
- 費用頁註明牌價日期（「API 牌價 11/28 更新」）；匯出的 `costs.prices` 記錄來源、取得時間與最近一次錯誤。
- 驗證：解析器對現行頁面讀出 21 個模型，內建表的 14 個模型價格全部一致；空頁面、缺段落、格式壞掉的儲存格、
  不合理的價格順序都被拒絕。暫存資料夾實跑：正常網址取得官方價格；404 網址記錄錯誤並退回內建價格。
  兩者差額全部來自 Haiku 5.5 長提示（近 30 天 $52 → $255）。

## 2026.11.28

- **第十頁「費用」**：把近 30 天的 token 照 API 牌價換算成美元，和訂閱月費比較（「是 $100 方案的 34 倍」）。
  小：近 30 天估價、倍數、每日長條；中：近 30 天／今天與本月／快取省下三格，加每日長條；大：再加各模型與各月份排行。
  比較的月費在設定頁「外觀」切換 $20／$100／$200（預設 $100）。Script 選「Claude Token 用量・費用」，Mac 會自動放好這份頁面腳本。
- Mac 匯出新增 `costs`：`daily`（近 30 天每日估價）、`models`（各模型，前 5）、`months`（帳本裡最近 6 個月與有紀錄的天數）。
  近 30 天逐筆計價，快取寫入分 5 分鐘與 1 小時；月份用 CSV 帳本，快取寫入時效以近 30 天的 1 小時比例估。
- 驗證：以暫存資料夾實跑匯出，`costs.daily` 加總等於既有的 `cost_usd`；預覽器以示範資料截小／中／大三種尺寸。

## 2026.11.27.8（文件）

- README、CLAUDE.md 統一改成「在 Script 清單選頁面」：頁面表第一欄改為 Script 名稱（「Claude Token 用量」與「・<頁名>」），
  拿掉安裝步驟、鎖定畫面與 iPhone 端各處「Parameter 留空／填參數」的說明；iPhone 步驟從 4 步改為 3 步。
  腳本沒改，以前在 Parameter 填過頁名的小工具照樣有效。

## 2026.11.27.8

- 修正 2026.11.27.7 的刷新按鈕：實機上系統的 `addRefreshButton` 是約 40 pt 的圓形按鈕，把標題列撐高，iOS 因此把整頁的字縮小。
  改成**整條標題列就是重新整理按鈕**（`WidgetStack.setAction`，外觀沿用標題列本身），右邊只放一個小的 ↻ 圖示提示，版面高度與原本相同。
  點標題列＝就地重畫；點其他地方仍是打開 Scriptable。實機確認：重畫後顯示「2 分鐘前」的資料。

## 2026.11.27.7

- **刷新按鈕 ↻**：每頁標題列右邊加一個「↻」（Scriptable 的互動式按鈕 `addRefreshButton`，iOS 17 以上），點一下小工具就在主畫面重畫，
  不必打開 Scriptable。設定頁「外觀」可關閉。舊版 Scriptable 沒有這個方法時不顯示。
- 背景：Mac 每 5 分鐘把資料寫進 iCloud、上傳沒有延遲，但手機何時從 iCloud 載下新檔、iOS 何時重畫小工具都不由腳本決定；
  這個按鈕讓你看到舊資料時能就地重新讀一次。
- 預覽器以藍色「↻」示意按鈕位置，實機按鈕外觀由系統決定。

## 2026.11.27.6

- 設定頁的預覽改成每頁一列、右邊「小／中／大」三個按鈕，三種尺寸都能在 App 裡直接預覽（原本只有大尺寸）。
  已在 iPhone 實機確認版面，README 設定頁段落加上實機截圖；頁面腳本也已在實機的 Script 選單中出現並可選。

## 2026.11.27.5

- **頁面改用選的**：Mac 背景匯出自動在 Scriptable 資料夾放 8 份頁面腳本「Claude Token 用量・趣味／更多／狀態／寵物／額度／日曆／洞察／速度」，
  內容與主腳本相同，依自己的名稱決定頁面。編輯小工具時在 Script 清單直接選，Parameter 不用填（有填仍以它為準）。
  頁面腳本跟著 iCloud 上的主腳本更新（包括在 App 裡一鍵更新後），內容相同就不重寫；在頁面腳本裡按一鍵更新會更新主腳本。
  `USAGE_WIDGET_PAGE_SCRIPTS=0` 可關閉。
- 驗證：以暫存資料夾實跑匯出，產生 8 份與主腳本完全相同的檔案，第二次匯出不重寫；以 node 模擬 `Script.name()` 確認五種組合選到正確頁面。

## 2026.11.27.4

- 手機讀到的資料若已舊於 10 分鐘（Mac 早已寫進 iCloud，但手機還沒載下新檔），請 iOS 2 分鐘後再刷新一次（原本 5 分鐘），
  讓剛開始的 iCloud 下載有機會在下一次刷新時用上。實際刷新時間仍由 iOS 決定。
- 查證：Mac 整晚每 5 分鐘匯出、iCloud 上傳狀態 caught-up；手機顯示「3 小時前」時，舊的是手機上的 iCloud 副本，不是 Mac 停止更新。

## 2026.11.27.3

- 新頁面遇到手機上還是舊資料時（例如速度頁上線前產生的資料），提示改為寫出手機那份資料的產生時間，並說明點一下小工具即可重新讀取；
  原本的「資料還是舊版」容易被誤會成 Mac 沒更新。

## 2026.11.27.2

- **第九頁「速度」**：各模型 tok/s。Mac 端從逐字稿的時間戳、`thinkingDurationMs` 與 `toolInputStreamMs` 算出每則回覆的
  含等待速度、等第一個字的時間、生成速度、思考速度與工具輸入速度，近 30 天取中位數，回覆少於 30 則的模型不列。
  為了找到每則回覆「從哪一刻開始」，匯出時多讀每一行的 uuid 與時間（用正規表示式，不整行解析）；匯出時間約 13 → 17 秒。
- 驗證：用一支獨立腳本與匯出程式各算一次，五個模型的數字完全一致；並以單則回覆手算比對
  （1,399 token：思考 214 token／2.46 秒、工具輸入 1,185 token／8.78 秒、等第一個字 0.78 秒）。

## 2026.11.27.1

- 修正：「送一則測試通知」原本立刻送出，Scriptable 開在前景時 iOS 通常不跳橫幅，看起來像沒反應。改成 5 秒後送出，並提示先回到主畫面或鎖定螢幕；
  排定失敗會直接顯示錯誤訊息。
- 實機確認：測試通知已送達；開著睡眠專注模式時會收進「專注模式期間」而不跳橫幅，README 與 CLAUDE.md 加上允許 Scriptable 的設定方法。
- 新增：設定頁「查看已排定與已送出的通知」，列出排定中的通知（含送出時間）與通知中心裡的通知，用來確認通知有沒有排上。

## 2026.11.27

依 [Scriptable 官方文件](https://scriptable.app/docs/)（已從 docs.scriptable.app 搬到 scriptable.app/docs）加入九項功能：

1. **通知**：額度重置那一刻推播（`setTriggerDate` 事先排定、同一 identifier 重排不重複）；5 小時額度超過門檻推播（每區段一次）；
   有 session 等你回應時推播並附「打開 session」按鈕（每個 session 的每一回合一次）。
2. **透明背景**：`backgroundStyle = "transparent"`（iOS／iPadOS 27.2 以上），卡片改半透明。
3. **SF Symbols**：標題、心跳、session 狀態改用 Apple 圖示（找不到圖示時退回文字）。
4. **語音**：從 Siri 執行時 `Speech.speak` 直接念出狀態。
5. **新版檢查與一鍵更新**：每 12 小時讀 GitHub 的 `VERSION`；有新版時小工具提示，設定頁可下載新版取代腳本（會檢查內容）。
6. **設定頁**：在 App 裡執行腳本改為 `UITable` 設定頁，設定存在 iCloud，小工具與 App 共用。
7. **主題**：預設、暖橘漸層、夜空（`LinearGradient`）。
8. **提醒事項與行事曆**：每週額度超過門檻建提醒事項；每週重置時間寫進行事曆（預設關）。
9. **iPad 特大尺寸**：`extraLarge`、`extraLargePortrait` 使用大尺寸版面。

修正：鎖定畫面小工具不再被設定成首頁的背景色（官方文件：鎖定畫面預設透明）。

驗證：以模擬 Scriptable 物件實跑三種情境——小工具（排定兩則重置通知與一則等待通知）、App 設定頁（列出全部選項、切換主題與通知並存檔）、
Siri（輸出並朗讀摘要）；高用量資料會多一則門檻通知。主題以預覽器出圖。尚未在 iPhone 實機確認通知、權限詢問、透明背景與一鍵更新。

## 2026-11-27

### 修正

- **誤報「心跳停了」**：原本拿手機現在的時間去比心跳時間，手機上的資料只要舊了（iOS 晚刷新、iCloud 慢），
  就會誤報心跳停止。改成以 Mac 產生這份資料的時間來判斷；資料本身多舊仍顯示在右上角（超過 90 分鐘變橘色）。
  以兩組資料驗證：資料舊 20 分鐘但心跳正常 → 顯示「連線正常」；心跳比資料早 13 分鐘 → 顯示「心跳停了 13 分鐘」。
- **「20 min, 44 sec前」**：右上角的更新時間原本交給 iOS 即時顯示，會跟著手機的地區格式變成英文並帶秒數。
  改回中文純文字（「剛剛」「N 分鐘前」「N 小時前」）。重置倒數仍是即時跳動的計時器。

## 2026-11-26（深夜）

### 第八頁「洞察」：每則回覆背後發生了什麼

Mac 端多讀逐字稿裡的使用者與系統紀錄（不只帶 usage 的回覆），近 30 天新增 `insights`：

| 指標 | 來源欄位 |
| --- | --- |
| 你送出的訊息數、你說一句它回幾次 | 使用者訊息（排除工具結果、系統注入、子代理與壓縮摘要） |
| 每回合平均動手幾次 | 回覆的 `stop_reason`：`tool_use` ÷ `end_turn` |
| 思考占輸出、思考時間中位數與 p90 | `usage.output_tokens_details.thinking_tokens`、`thinkingDurationMs` |
| 工具成功率、逾時 | `tool_result.is_error`、`toolUseResult.timedOutAfterMs` |
| 中斷、壓縮對話與當時 token 數、API 錯誤 | `[Request interrupted`、`compact_boundary.compactMetadata.preTokens`、`api_error` |
| 子代理實際模型 | `toolUseResult.resolvedModel` |
| 自動核准／親手核准／擋下 | `permissionDecision` |
| Claude Code 版本、碰過的 git 分支數 | `version`、`gitBranch` |

使用者訊息的分類以抽樣檢查：計入的都是人打的指令，任務通知、子代理訊息、壓縮摘要與圖片說明都被排除。
匯出時間由約 4 秒增為約 13 秒（每 5 分鐘一次、低優先權）。

## 2026-11-26（晚）

### 新功能

- **鎖定畫面小工具**：圓形（5 小時額度圓環；有人等你時寫「等你 N」）、長方形（額度、即時倒數、每週額度、今天用量）、
  單行（一句話摘要）。全白繪製，由 iOS 依鎖定畫面配色上色。
- **第七頁「日曆」**：半年使用熱力圖（中尺寸 26 週、大尺寸 20 週較大的格子），目前與最長連續天數、最忙的一週。
  Mac 端新增 `calendar`（182 天每日用量，來自 CSV 帳本，逐字稿被清掉的日子也在）與 `best_streak`。
- **Siri 語音摘要**：從捷徑或 Siri 執行時回傳一句可朗讀的話（額度、剩多久重置、誰在等你、今天用量）。
- 預覽器：`&lock=1` 看鎖定畫面三種樣式。

驗證：預覽器檢查日曆三種尺寸與鎖定畫面三種樣式，無超框；Siri 摘要以 node 實跑（有資料／讀不到資料兩種）；Mac 端匯出在背景服務實跑、產出 182 天日曆。
尚未在 iPhone 實機確認鎖定畫面的實際字級與上色（Scriptable 官方文件站目前無法連線，依已知 API 實作）。

## 2026-11-26

### 交給 Claude 就能自動設定

在 Mac 打開 Claude Code，貼上 README 最上面那一句，Claude 會依 [CLAUDE.md](CLAUDE.md)：

1. 取得 repo（`~/claude-usage-widget`）
2. `doctor.sh --pre` 檢查環境
3. 問兩個選項：插電時是否保持清醒、是否要心跳
4. 執行 `install.sh`
5. `doctor.sh --wait` 驗證全部 `[OK]`
6. 帶使用者做 iPhone 上的 4 步（安裝 Scriptable、加小工具、選腳本、填參數；Apple 不允許程式代勞）

新增檔案：

| 檔案 | 作用 |
| --- | --- |
| `CLAUDE.md` | 給 Claude 的安裝說明書：完成條件、每一步的指令、iPhone 步驟範本、規則與疑難排解。Claude Code 開這個 repo 時會自動讀 |
| `AGENTS.md` | 讓 Codex、Cursor 等其他 AI 工具也找到同一份流程 |
| `doctor.sh` | 健檢：每項 `[OK]`／`[!!]`（必須修）／`[--]`（建議），附修法 |

CLAUDE.md 規定代理不能做的事：不從終端機直接寫 iCloud 上的資料檔（會讓背景服務之後卡住）、不讀不印任何登入憑證、
只動這個工具自己的檔案、不替使用者在 App Store 下載或購買。

其他改進：

- 先裝 Mac 端、後裝 Scriptable 也可以：背景匯出發現 Scriptable 資料夾出現後，5 分鐘內自動放好小工具腳本，不必重跑安裝。
- 修正：bash 變數後面緊接中文時會被誤讀成變數名稱的一部分。

驗證：

- 已安裝的 Mac 上 `doctor.sh` 13 項全部 `[OK]`、結束碼 0；空的家目錄正確列出 6 個 `[!!]`、結束碼 1。
- 「晚裝 Scriptable」情境：腳本自動補上，內容與原檔一致。
- 從 GitHub 重新 clone：`.sh` 可直接執行，`doctor.sh --pre` 通過，`install.sh` 在隔離的假家目錄安裝成功。
- 尚未驗證：在一台全新的 Mac 上由另一位使用者把那句話交給 Claude、從頭跑完。

### 六頁 × 三種尺寸模擬圖

README 每一頁改成小／中／大對照表，共 18 張（示範資料，不含任何真實帳號資訊），由預覽器的 `only=`／`shot=` 單一小工具模式輸出。
預覽器同時修正：WebKit 下文字只超出一點點時會被截成「…」，現在與 iPhone 一樣先縮小字級。

### 第一版

- iPhone Scriptable 小工具，六頁：用量、趣味、更多、狀態、寵物（小克）、額度；小、中、大三種尺寸。
- Mac 端：每 5 分鐘匯出用量與方案額度、每分鐘心跳（Claude Desktop、Remote Control、網路），插電時可保持清醒。
- 「幾分鐘前」與重置倒數由 iOS 即時跳動；額度一重置就請 iOS 刷新。
- 安裝／移除腳本、瀏覽器預覽器與示範資料、MIT 授權。
