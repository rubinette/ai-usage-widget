# AI 用量小工具（iPhone 主畫面 × Mac）

把 Mac 上 `claude`（Claude Code）、`codex`（OpenAI Codex）與 `agy`（Antigravity）CLI 的使用量與方案額度顯示在 iPhone 主畫面的 Scriptable 小工具上。
資料由 Mac 背景服務每 5 分鐘產生，經 iCloud 雲碟送到手機，不經過任何第三方伺服器。

| 各家方案額度 | Claude 用量 |
| :-: | :-: |
| <img src="docs/images/widgets/14-plans-large.png" width="340" alt="各家方案額度頁"> | <img src="docs/images/widgets/1-usage-large.png" width="340" alt="Claude 用量頁"> |

```
Mac（每 5 分鐘）                         iCloud 雲碟                    iPhone
~/.claude/projects 的使用紀錄    ─┐
Antigravity CLI 本機對話紀錄     ─┼─▶ ai-usage.json ─▶ Scriptable 小工具（9 頁 × 3 尺寸）
claude、codex、agy 額度與 Codex  ─┘
```

- **跨工具總覽與個別頁面**：「各家」（主腳本「AI Token 用量」）並排顯示 Claude、ChatGPT（Codex）與 Antigravity 的 5 小時與每週額度；「Claude」、「Codex」與「Antigravity」各有一頁每日 token 用量，三頁版面相同；「Claude 額度」、「Codex 額度」與「Antigravity 額度」各有自己的額度頁（圓環儀表、即時倒數與速度推估），三頁共用版面。
- **Claude Code 統計**：Claude（用量）、Claude 額度與 Claude 費用 3 頁統計本機 Claude Code CLI 紀錄，頁名都有「Claude」，在 Script 清單裡不會跟 Codex、Antigravity 的頁面搞混。鎖定畫面、Siri 語音摘要與推播通知支援各家額度。

## 交給 AI 代理自動設定（推薦）

在 Mac 打開 `claude`、`codex` 或 `agy` 等終端機 AI 工具，貼上這一句：

> 請幫我安裝 https://github.com/rubinette/ai-usage-widget 這個 iPhone 小工具：照 repo 裡 CLAUDE.md 的步驟在這台 Mac 設定好、跑 doctor.sh 驗證，再帶我完成 iPhone 上的步驟。

AI 代理會檢查環境、執行 `install.sh`、用 `doctor.sh` 驗證，再告訴你 iPhone 上剩下的 3 步（安裝 Scriptable、加小工具、從 Script 清單選頁面）。iPhone 的部分 Apple 不允許程式代勞，需要你自己點。

之後想改版面，也可以直接請 AI 代理修改，例如「大尺寸用量頁加一張快取圖」，它會先用預覽器給你看，確認後再更新到手機。

## 手動安裝（不用 AI 代理也可以）

1. 下載：`git clone https://github.com/rubinette/ai-usage-widget`，或按 Code → Download ZIP 解壓縮。
2. Mac：在資料夾裡依序執行 `bash doctor.sh --pre`、`bash install.sh`、`bash doctor.sh --wait`（全部 `[OK]` 就完成）。
3. iPhone：安裝 Scriptable，加一個 Scriptable 小工具，Script 直接選想看的頁面（例如「AI Token 用量」看各家額度，或「AI Token 用量・Claude 費用」）。

## 會看到什麼

小工具有九頁，在「編輯小工具」的 **Script** 清單直接選：「AI Token 用量」是各家額度頁，其他頁是「AI Token 用量・<頁名>」，顯示 Claude Code 資料的頁名都有「Claude」（Mac 會自動放好這 8 份頁面腳本，內容與主腳本相同，只是依名稱決定頁面），不需要填 Parameter。每頁都有小、中、大三種尺寸。以前在 Parameter 填過頁名的小工具照樣有效，不必改。不想要頁面腳本可在 LaunchAgent 加環境變數 `USAGE_WIDGET_PAGE_SCRIPTS=0`。

| Script 名稱 | 頁面 | 適用工具 | 內容 |
| --- | --- | --- | --- |
| AI Token 用量 | 各家方案額度 | Claude / Codex / Antigravity | Claude、ChatGPT（Codex）、Antigravity 的 5 小時與每週額度並排，各自的重置時間 |
| AI Token 用量・Codex | Codex 用量 | Codex | Codex 每天用了多少 token：近 30 天總量與前 30 天比較、最新一天、累計與全帳號統計標示、每日長條圖、半年熱力圖（含連用／最長天數）、單日最高、ChatGPT 的 5 小時與每週額度 |
| AI Token 用量・Codex 額度 | Codex 方案額度 | Codex | ChatGPT（Codex）5 小時與每週額度圓環儀表、即時倒數到重置、照目前速度重置前會用到多少與方案標籤 |
| AI Token 用量・Antigravity | Antigravity 用量 | Antigravity | Antigravity 每天用了多少 token：近 30 天總量（含實際／快取明細）與前 30 天比較、今天、累計與涵蓋期間（天數與起算日）、每日長條圖、半年熱力圖（含連用／最長天數）、單日最高、用得最多那一組的 5 小時與每週額度 |
| AI Token 用量・Antigravity 額度 | Antigravity 方案額度 | Antigravity | Antigravity 主池（用得最多那一組模型）圓環儀表、即時倒數與速度推估，並在同一頁下方列出其餘模型組額度 |
| AI Token 用量・Antigravity 費用 | Antigravity API 估價 | Antigravity | 照 Google Gemini API 牌價換算近 30 天值多少錢、是訂閱月費的幾倍、今天與本月、快取省下多少、各模型與各月份 |
| AI Token 用量・Claude | 用量 | Claude Code | Claude Code 每天用了多少 token：近 30 天總量（含實際／快取明細）與前 30 天比較、今天、累計與涵蓋期間（天數與起算日）、每日長條圖、半年熱力圖（含連用／最長天數）、單日最高、5 小時與每週額度 |
| AI Token 用量・Claude 額度 | 方案額度 | Claude Code | 圓環儀表、即時倒數到重置、照目前速度重置前會用到多少 |
| AI Token 用量・Claude 費用 | API 估價 | Claude Code | 照 API 牌價換算近 30 天值多少錢、是訂閱月費的幾倍、今天與本月、快取省下多少、各模型與各月份 |

另外還有**鎖定畫面小工具**（圓形、長方形、單行）與 **Siri 語音摘要**，見下方。

以下是 9 頁 × 3 種尺寸的模擬圖（示範資料，非真實帳號）。實機字型寬度會略有不同。

### Claude 用量

| 小 | 中 | 大 |
| :-: | :-: | :-: |
| <img src="docs/images/widgets/1-usage-small.png" width="170" alt="Claude 用量・小"> | <img src="docs/images/widgets/1-usage-medium.png" width="340" alt="Claude 用量・中"> | <img src="docs/images/widgets/1-usage-large.png" width="340" alt="Claude 用量・大"> |

Claude、Codex、Antigravity 三個用量頁版面相同，只有顏色不同：近 30 天總量（含快取）、今天或最新一天、累計與涵蓋期間（本機帳本顯示天數與起算日，Codex 標示「全帳號統計」）三格，下面是每日長條圖（大尺寸加「半年紀錄」標題列顯示連用／最長天數與半年熱力圖；小尺寸底部顯示累計與連用天數），
最下面一行是單日最高與這一家方案的 5 小時、每週額度。長條用平方根高度，用量特別多的一天不會把其他天壓平。Claude 的熱力圖只看實際使用（不含快取）。

iPhone 實機（中尺寸）：標題列右邊的 ↻ 表示整條標題列可以點，點了就在主畫面重新整理，不必打開 Scriptable（iOS 17 以上）。

<img src="docs/images/app/home-medium-refresh.png" width="435" alt="iPhone 實機的用量頁中尺寸小工具，標題列右邊有重新整理圖示">

### Claude 額度

| 小 | 中 | 大 |
| :-: | :-: | :-: |
| <img src="docs/images/widgets/6-limits-small.png" width="170" alt="Claude 額度・小"> | <img src="docs/images/widgets/6-limits-medium.png" width="340" alt="Claude 額度・中"> | <img src="docs/images/widgets/6-limits-large.png" width="340" alt="Claude 額度・大"> |

### 各家

| 小 | 中 | 大 |
| :-: | :-: | :-: |
| <img src="docs/images/widgets/14-plans-small.png" width="170" alt="各家・小"> | <img src="docs/images/widgets/14-plans-medium.png" width="340" alt="各家・中"> | <img src="docs/images/widgets/14-plans-large.png" width="340" alt="各家・大"> |

ChatGPT 列的是 ChatGPT 方案裡 Codex 的 5 小時與每週額度，是 Codex 向 OpenAI 即時查到的帳號額度。
Antigravity 依模型分兩組（Gemini、Claude／GPT），各有 5 小時與每週額度。Mac 沒有的那一家不會出現。

### Codex

| 小 | 中 | 大 |
| :-: | :-: | :-: |
| <img src="docs/images/widgets/15-codex-small.png" width="170" alt="Codex・小"> | <img src="docs/images/widgets/15-codex-medium.png" width="340" alt="Codex・中"> | <img src="docs/images/widgets/15-codex-large.png" width="340" alt="Codex・大"> |

數字是 OpenAI 替你的帳號統計的每日 token 數，包含別台裝置與雲端的 Codex，不只這台 Mac。
OpenAI 的統計大約晚一到兩天，所以第二格通常是「最新一天」並寫出是哪一天（統計到 Mac 匯出的當天才會寫「今天」）；日期以 UTC 劃分。

### Codex 額度

| 小 | 中 | 大 |
| :-: | :-: | :-: |
| <img src="docs/images/widgets/18-codex-limits-small.png" width="170" alt="Codex 額度・小"> | <img src="docs/images/widgets/18-codex-limits-medium.png" width="340" alt="Codex 額度・中"> | <img src="docs/images/widgets/18-codex-limits-large.png" width="340" alt="Codex 額度・大"> |

與「Claude 額度」共用版面，顯示 Codex 所使用的 ChatGPT 方案（如 Plus／Pro）5 小時與每週額度圓環、即時倒數與大尺寸的速度推估。

### Antigravity

| 小 | 中 | 大 |
| :-: | :-: | :-: |
| <img src="docs/images/widgets/16-antigravity-small.png" width="170" alt="Antigravity・小"> | <img src="docs/images/widgets/16-antigravity-medium.png" width="340" alt="Antigravity・中"> | <img src="docs/images/widgets/16-antigravity-large.png" width="340" alt="Antigravity・大"> |

數字來自這台 Mac 上 `agy` CLI 的本機對話逐字稿（`~/.gemini/antigravity-cli/brain/`）與本機帳本 `antigravity-daily.csv`，以本地日期彙整。
總用量含未快取輸入、輸出（含思考）與快取讀取，並同時標註實際使用與快取；只計這台 Mac 的本機對話，不含遠端代理或別台裝置。

### Antigravity 額度

| 小 | 中 | 大 |
| :-: | :-: | :-: |
| <img src="docs/images/widgets/19-antigravity-limits-small.png" width="170" alt="Antigravity 額度・小"> | <img src="docs/images/widgets/19-antigravity-limits-medium.png" width="340" alt="Antigravity 額度・中"> | <img src="docs/images/widgets/19-antigravity-limits-large.png" width="340" alt="Antigravity 額度・大"> |

與「Claude 額度」共用版面，顯示用得最多的 Antigravity 模型組（例如 Gemini 或 Claude/GPT）5 小時與每週額度圓環、即時倒數與速度推估，並在小／中／大三種尺寸下方同步列出其餘模型組的額度與重置狀態。

### Antigravity 費用

| 小 | 中 | 大 |
| :-: | :-: | :-: |
| <img src="docs/images/widgets/17-antigravity-cost-small.png" width="170" alt="Antigravity 費用・小"> | <img src="docs/images/widgets/17-antigravity-cost-medium.png" width="340" alt="Antigravity 費用・中"> | <img src="docs/images/widgets/17-antigravity-cost-large.png" width="340" alt="Antigravity 費用・大"> |

與「Claude 費用」版面相同，依本機 `agy` CLI 對話紀錄與 `antigravity-daily.csv` 帳本估算近 30 天、每日、各模型與各月份的 API 費用（扣除模型推理階級後綴比對牌價；若選用 Claude 模型則比對 Anthropic 牌價）。比較的訂閱月費在設定頁切換（Google AI Pro $20／AI Ultra $250，預設 $20）。

**Gemini 牌價自動更新**：Mac 匯出時每天最多讀一次 Google Gemini API 官方定價頁（[pricing.md.txt](https://ai.google.dev/gemini-api/docs/pricing.md.txt)），存在 `~/.ai-usage-widget/gemini-prices.json`；讀不到時沿用上次成功的價格或退回 `mac/prices.go` 內建的 `builtinGeminiPrices`。不想連網同樣可設 `USAGE_WIDGET_PRICE_FETCH=0`。

### Claude 費用

| 小 | 中 | 大 |
| :-: | :-: | :-: |
| <img src="docs/images/widgets/13-cost-small.png" width="170" alt="Claude 費用・小"> | <img src="docs/images/widgets/13-cost-medium.png" width="340" alt="Claude 費用・中"> | <img src="docs/images/widgets/13-cost-large.png" width="340" alt="Claude 費用・大"> |

把每則回覆的 token 照 API 牌價換算：輸入、輸出、快取讀取，以及快取寫入（5 分鐘 1.25 倍、1 小時 2 倍輸入價）。
近 30 天、每日與各模型從逐字稿逐筆算；各月份用 `usage-daily.csv` 帳本（逐字稿刪掉後仍保留），帳本不分快取寫入的時效，
所以用近 30 天的 1 小時寫入比例估。比較的訂閱月費在設定頁切換（Pro $20／Max $100／Max $200，預設 $100）。

這是「如果改用 API 付費要付多少」的估算，不是實際帳單：訂閱只收月費，用量看 5 小時與每週額度。只算這台 Mac 上 Claude Code 的紀錄，
claude.ai 網頁、手機 App 與其他電腦的用量不在內。

**牌價自動更新**：Mac 匯出時每天最多讀一次 Anthropic 官方定價頁（[pricing.md](https://platform.claude.com/docs/en/about-claude/pricing.md)），
解析模型價格表（輸入、5 分鐘與 1 小時快取寫入、快取讀取、輸出），存在 `~/.ai-usage-widget/api-prices.json`；小工具會寫「API 牌價 11/28 更新」。
Haiku 5.5 提示超過 10 萬 token 的請求依官方規則用較高的價格。讀不到（離線、頁面改版）時沿用上次成功的價格，失敗後一小時才再試；
從沒成功過就用 `mac/prices.go` 內建的 `builtinPrices`，小工具寫「內建 API 牌價」。不想連網可設環境變數 `USAGE_WIDGET_PRICE_FETCH=0`。
未計入：Fast mode、Batch、US-only 推論的加價或折扣；各月份（帳本）不分 Haiku 長提示。

### 鎖定畫面

| 圓形 | 長方形 | 單行（時間上方） |
| :-: | :-: | :-: |
| <img src="docs/images/widgets/8-lock-circular.png" width="88" alt="鎖定畫面・圓形"> | <img src="docs/images/widgets/8-lock-rectangular.png" width="188" alt="鎖定畫面・長方形"> | <img src="docs/images/widgets/8-lock-inline.png" width="256" alt="鎖定畫面・單行"> |

選主腳本「AI Token 用量」（或只有 Claude 時）會依現有工具顯示各家摘要；改選「AI Token 用量・Claude／Codex／Antigravity」則只顯示對應工具的額度與用量：
圓形顯示最高用量或指定工具的 5 小時圓環，長方形列出各家 5 小時與每週百分比及倒數（單一工具時帶進度條），單行是一句話摘要。
iOS 會依鎖定畫面配色自動上色，所以實際顏色跟著你的桌布。加法：長按鎖定畫面 → 自訂 → 鎖定畫面 → 點小工具區 → Scriptable →
選樣式 → 點它選「AI Token 用量」或「AI Token 用量・Claude／Codex／Antigravity」。

### Siri 語音摘要

「捷徑」App 新增捷徑：動作加 Scriptable 的「Run Script」選「AI Token 用量」，捷徑取名「AI 狀態」或「Claude 狀態」。
之後對 Siri 說該捷徑名稱，Siri 會念出目前各家的額度（若在 Parameter 指定 `Claude`、`Codex` 或 `Antigravity` 則只念該工具，不必再加「朗讀文字」動作）：

> AI 狀態：Claude 5 小時用了百分之42，1 小時 41 分後重置，每週用了百分之31；ChatGPT 5 小時用了百分之23，每週用了百分之58；Antigravity Gemini 5 小時用了百分之35，每週用了百分之12。

### App 總覽、明細與設定（在 Scriptable 裡執行腳本）

在 Scriptable 點「AI Token 用量」或任一頁面腳本，會打開整合總覽、明細與設定的 App 畫面（選項存在 iCloud，小工具與 App 共用）：

- **總覽頁**：並排查看 Claude、ChatGPT（Codex）與 Antigravity 目前額度、單一工具快取過時警示、消耗速度過快預警，以及近 30 天用量與估價合計（Claude＋Antigravity），支援原地重讀 iCloud 資料；有新版時頂部顯示提示列。點任一家可直接進入該家明細。
- **各家明細頁（Claude／Codex／Agy）**：主畫面小工具與「`ai-usage.json`」共用的完整欄位一覽，包含未快取輸入、輸出、快取寫入／讀取明細、回覆數、前 5 名模型費用、近 6 個月歷史，以及 Antigravity 各模型 token 排行與 Codex 近 7 天／近 6 個月統計。
- **設定頁**：切換「設定」分頁，保留全部 9 頁（小／中／大）與鎖定畫面預覽、通知開關（新增每週高用量推播，並於高用量推播內文帶上消耗耗盡推估）、主題與透明背景、方案月費、提醒事項／行事曆與一鍵檢查／更新版本。

<img src="docs/images/app/settings-preview.png" width="320" alt="設定頁的預覽區：每頁各有小、中、大三個按鈕">

（iPhone 實機截圖）

| 區塊 | 選項 |
| --- | --- |
| 總覽與明細 | 頂部導覽列切換「總覽／Claude／Codex／Agy／設定」，看每一個方案的 5 小時與每週額度、輸入／輸出／快取拆解、前 5 名模型費用與 6 個月歷史 |
| 預覽 | 每頁各有「小／中／大」三個按鈕，點了直接預覽該尺寸；鎖定畫面長方形／圓形可切換「各家／Claude／Codex／Agy」 |
| 通知 | **額度重置時通知**（各家 5 小時與每週額度回滿的那一刻，事先排好、時間準）、**5 小時與每週額度用到門檻時通知**（70／80／90%，各家每個區段一次，內文含重置時間與耗盡推估）、送一則測試通知 |
| 外觀 | **主題**：預設／暖橘漸層／夜空；**透明背景**（顯示桌布，iOS 27.2 以上）；**點標題列重新整理 ↻**（點小工具最上面那一列就地重畫，不必打開 Scriptable；iOS 17 以上，預設開）；**Claude 費用頁方案**：$20／$100／$200（預設 $100）；**Antigravity 費用頁方案**：$20／$250（Google AI Pro $20／AI Ultra $250，預設 $20） |
| 提醒事項與行事曆 | 各家每週額度用到門檻時建一則提醒事項、把各家每週額度重置時間寫進行事曆（第一次會詢問權限） |
| 版本 | 自動檢查新版（每 12 小時讀一次 GitHub 上的 `VERSION`，不傳出任何資料）；有新版時小工具底部與 App 頂部會提示，設定頁可一鍵更新 |

| 夜空 | 暖橘漸層 |
| :-: | :-: |
| <img src="docs/images/widgets/10-theme-night-large.png" width="300" alt="夜空主題"> | <img src="docs/images/widgets/11-theme-warm-large.png" width="300" alt="暖橘漸層主題"> |
| <img src="docs/images/widgets/10-theme-night-medium.png" width="300" alt="夜空主題・中"> | <img src="docs/images/widgets/11-theme-warm-medium.png" width="300" alt="暖橘漸層主題・中"> |

圖示使用 Apple 的 SF Symbols（模擬圖以色點代替，實機是真正的圖示）。iPad 的特大尺寸會使用大尺寸版面。

開了專注模式（例如睡眠）時，通知會收進「專注模式期間」而不跳橫幅；想讓它照常提醒，到「設定 → 專注模式 → 該模式 → 允許的通知 → App」加入 Scriptable。

通知只能在腳本執行時排定（小工具刷新或你點開時）：「額度重置」時間事先知道，會準時送達。

右上角是資料產生的時間：小尺寸寫時刻（例如 16:27），中、大尺寸寫「幾分鐘前」，超過 90 分鐘沒更新會變橘色；若某個工具額度因暫時查詢失敗而沿用 10 分鐘以上的 `last-good` 舊快取，標題列、「各家」頁該列與 App 總覽都會以橘色標示實際快取時間（例如「快取 25 分前」）。若依目前消耗速度會在重置前用完，「各家」與「額度」頁會直接標示預估耗盡時間（例如「約 1 天 22 小時用完」）。
重置倒數由 iOS 即時跳動；其他數字在小工具刷新時更新（Mac 每 5 分鐘產生一次資料，
iOS 自己決定多久刷新小工具，通常 5–30 分鐘）。小工具點一下會打開 Scriptable 立刻重抓。

## 需要

- macOS 13 以上，已用過 `claude` CLI（會有 `~/.claude/projects/`）。Mac 端是編好的執行檔，不必另外裝 Python 或 Go。
- iPhone 安裝 [Scriptable](https://apps.apple.com/app/scriptable/id1405459188)，Mac 與 iPhone 登入同一個 Apple 帳號並開啟 iCloud 雲碟。
- Claude 額度（5 小時、每週）需要 Mac 上有登入訂閱方案的 `claude` CLI（`~/.local/bin/claude`）；沒有的話「額度」頁會留空。
- 「各家」頁的 ChatGPT 額度與「Codex」、「Codex 額度」頁需要 Mac 上有登入過的 `codex` CLI；「各家」頁的 Antigravity 額度與「Antigravity 額度」頁需要登入過的 `agy` CLI，「Antigravity」與「Antigravity 費用」頁另外讀本機的 `agy` CLI 對話紀錄（`~/.gemini/antigravity-cli/brain/`）。
  每次匯出時，Mac 用它們自己的查詢讀額度（`codex app-server` 的 `account/rateLimits/read`、`agy -p /usage`），本工具不讀任何登入資料。

## Mac 端安裝

```bash
bash install.sh
```

可重複執行，重新安裝會先停掉舊服務再換成新版。

安裝內容：

| 位置 | 用途 |
| --- | --- |
| `~/.ai-usage-widget/ai-usage-widget` | 背景服務的執行檔：`export` 每 5 分鐘讀本機 CLI 紀錄與額度，寫 `usage-daily.csv`、`antigravity-daily.csv`（帳本）與 iCloud 的 `ai-usage.json` |
| `doctor.sh` | 健檢：安裝前後都能跑，逐項列出 `[OK]`／`[!!]`／`[--]` 與修法 |
| `~/Library/LaunchAgents/ai-usage-widget.export.plist` | 每 5 分鐘執行一次匯出的背景服務 |
| iCloud `Scriptable/AI Token 用量.js` | iPhone 小工具腳本（含 8 份各頁腳本複本） |

第一次安裝後，macOS 會跳出視窗詢問是否允許 `ai-usage-widget` 取用 iCloud 雲碟的檔案，請按「允許」。
沒按之前背景匯出每次卡 2 分鐘後失敗，小工具不會更新；按了之後，之後更新 Mac 端也不必再按。

立刻重跑一次匯出：

```bash
launchctl kickstart -k gui/$(id -u)/ai-usage-widget.export
```

> 注意：`ai-usage.json` 只能由背景服務寫。從終端機直接執行 `ai-usage-widget export` 寫 iCloud 的檔案，
> 之後背景服務可能永遠卡在開檔（macOS 對 iCloud 檔案的限制）。要手動測試請加
> `USAGE_WIDGET_DIR=/tmp/某個資料夾` 寫到別處。

### 終端機直接看狀態（`status`）

安裝時若 `~/.local/bin` 存在會建立捷徑 `~/.local/bin/ai-usage-widget`（或直接執行 `~/.ai-usage-widget/ai-usage-widget`），唯讀查看目前 iCloud 的 `ai-usage.json`（不觸發 CLI 查詢也不改寫資料）：

```bash
ai-usage-widget status             # 各家額度進度條、重置倒數、速度推估與 30 天用量／估價（含合計）
ai-usage-widget status --compact   # 單行摘要，適合 tmux 或 shell 提示列
ai-usage-widget status --json      # 輸出結構化 JSON（含即時有效百分比、速度推估與合計費用）
ai-usage-widget status -p claude   # 只看指定工具（claude／codex／antigravity）
ai-usage-widget status -w          # 每 5 秒自動刷新畫面（可用 -w 10 指定秒數）
```

可選傳入自訂 JSON 路徑，或設 `USAGE_WIDGET_DIR` 覆寫來源資料夾；`NO_COLOR=1` 可關閉 ANSI 色彩。

## 從舊版 `claude-usage-widget` 升級

在 repo 執行 `bash install.sh` 即可自動遷移：

1. 停掉並移除舊版 `claude-usage-widget.*` LaunchAgent。
2. 若 `~/.ai-usage-widget/` 尚未建立帳本與牌價快取，從 `~/.claude/token-usage/` 複製 `usage-daily.csv`、`antigravity-daily.csv` 與 `api-prices.json`（舊資料夾保留備份）。
3. 把 Scriptable 的 `claude-usage-settings.json` 遷移為 `ai-usage-settings.json`，並清除舊版 `Claude Token 用量*.js` 與 `claude-usage*.json`。
4. 因為執行檔換成 `ai-usage-widget`，macOS 會再問一次是否允許它取用 iCloud 雲碟的檔案，請按「允許」；iPhone 主畫面小工具請重新編輯並選擇「AI Token 用量」（各家）或「AI Token 用量・<頁名>」（Claude 的頁面是「AI Token 用量・Claude」、「AI Token 用量・Claude 額度」等）。

## iPhone 端

1. 打開 Scriptable，等「AI Token 用量」出現在腳本清單（iCloud 同步可能要一兩分鐘；如果安裝 Mac 端時還沒裝 Scriptable，背景匯出會在 5 分鐘內自動補上腳本）。點一下執行，可預覽每一頁。
2. 長按主畫面空白處 → 左上「＋」→ 搜尋 Scriptable → 選尺寸 → 加入。
3. 長按新的小工具 → 編輯小工具：Script 選想看的頁面——「AI Token 用量」（各家）或「AI Token 用量・Claude」（Claude 用量）、「AI Token 用量・Claude 費用」等。
4. 想多頁，就加多個小工具，或疊成「智慧型堆疊」上下滑。

選用：讓資料更常更新——「捷徑」→ 自動化 →「＋」→ App → 選常開的 App、勾「已關閉」、「立即執行」→
動作加 Scriptable 的「Run Script」選「AI Token 用量」。從捷徑執行時不會跳選單，只會更新手機上的資料。

## 修改

- 版面都在 `ios/AI Token 用量.js`，每一頁是一個函式：`usagePage`、`limitsPage`、`othersPage`、`codexPage`、`codexLimitsPage`、`antigravityPage`、`antigravityLimitsPage`、`costPage`、`antigravityCostPage`，鎖定畫面是 `lockPage`。
  三個用量頁（`usagePage`、`codexPage`、`antigravityPage`）共用 `usageLayout`，三個額度頁（`limitsPage`、`codexLimitsPage`、`antigravityLimitsPage`）共用 `limitsLayout`，兩個費用頁（`costPage`、`antigravityCostPage`）共用 `costLayout`，各自只整理資料送進共用版面。
  大尺寸用 `BIG` 與 `S(小, 大)` 切換字級；`contentWidth(family)` 從 `WIDGET_WIDTHS`（Apple 公布的各機型小工具寬度）算內容寬；固定寬度的列超過它，左右兩邊就會被邊框切掉。
  表上沒有的新機型，在小工具的 Parameter 填「尺規」，讀出實際寬度後加一列。
- 資料欄位在 Mac 端 `mac/summary.go` 的 `summary`（`summarize` 與 `export` 組出來）；加欄位後小工具才讀得到。
  Mac 端是 Go，改完執行 `bash mac/build.sh`（測試＋重編 `mac/ai-usage-widget`），把執行檔和原始碼一起 commit，再重跑 `bash install.sh`。
- 預覽：不用 iPhone 也能看版面。

  ```bash
  cp "ios/AI Token 用量.js" tools/preview/w.js
  cd tools/preview && python3 -m http.server 8765
  ```

  用瀏覽器開 `http://127.0.0.1:8765/?data=sample.json`（示範資料），預設畫各家、Claude、Claude 額度、Claude 費用、Codex、Codex 額度、Antigravity、Antigravity 額度、Antigravity 費用 9 頁 × 3 尺寸（加 `&lock=1` 看鎖定畫面，`&dark=1` 看深色模式）；
  `&pages=Claude 額度,Claude 費用` 只看指定頁（空字串是主腳本的各家頁）；`&pages=Claude&only=small&shot=1` 只畫一個小工具（README 的圖就是這樣截的）。想看自己的資料，把 iCloud 的 `ai-usage.json` 複製到 `tools/preview/`，網址拿掉 `?data=sample.json`。
  內容比小工具寬或高的會標紅框。預覽器的尺寸預設是在 402pt 寬的 iPhone 量的（中、大 360pt 寬，大尺寸 359pt 高），
  加 `&screen=393x852` 換成其他 iPhone（尺寸取自 Apple 的規格表）；
  實機字寬會略有差異，最後以手機為準。也可用 `node tools/verify_preview.mjs` 一次跑無頭 Chrome 溢出檢查（加 `--shots` 可重截全部 34 張 README 模擬圖）。
- 改完把 `.js` 覆蓋到 iCloud 的 Scriptable 資料夾（或貼進 Scriptable），在 Scriptable 裡執行一次即生效。

## 資料與隱私

- 只讀本機檔案：`~/.claude/projects/**/*.jsonl`（token 數、時間、模型名稱與快取寫入時效）與 `~/.gemini/antigravity-cli/brain/*/.system_generated/logs/transcript.jsonl`。**不讀對話內容。**
- 會寫進你自己 iCloud 的內容：用量數字與預估金額。
- 額度與 Codex 統計由 `claude -p /usage --no-session-persistence`、`codex app-server` 的 `account/rateLimits/read` 與 `account/usage/read`、`agy -p /usage` 取得；程式本身不讀取任何登入憑證，也不呼叫模型、不花 token。
- 「快取省下」與金額依公開 API 定價估算，不是你的實際帳單。
- 本專案與 Anthropic、OpenAI、Google 無關。

## 移除

```bash
bash uninstall.sh
```

再到 iPhone 刪除小工具與 Scriptable 腳本；不要的資料刪 `~/.ai-usage-widget/`（若有舊版備份則刪 `~/.claude/token-usage/`）。

## 更新紀錄

見 [CHANGELOG.md](CHANGELOG.md)。

## 授權與來源

MIT License，歡迎自由使用與修改。本專案 fork 自 [zeuikli/claude-usage-widget](https://github.com/zeuikli/claude-usage-widget)，與 Anthropic、OpenAI、Google 無關。
