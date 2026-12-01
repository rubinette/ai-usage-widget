package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// check reports on an ai-usage.json for doctor.sh, one [OK] / [!!] / [--] line per item, and returns the exit
// code: 1 when the data is 12 minutes old or more, or cannot be read. It only reads the file: only the LaunchAgent
// may write it.
func check(path string, now time.Time) int {
	var d struct {
		Generated string `json:"generated"`
		Last30    struct {
			Replies int64 `json:"replies"`
		} `json:"last30"`
		Costs struct {
			Prices priceMeta `json:"prices"`
		} `json:"costs"`
		Limits      []limit           `json:"limits"`
		Others      []otherPlan       `json:"others"`
		Codex       *codexUsage       `json:"codex"`
		Antigravity *antigravityUsage `json:"antigravity"`
	}
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &d)
	}
	var generated time.Time
	if err == nil {
		generated, err = time.Parse(time.RFC3339, d.Generated)
	}
	if err != nil {
		fmt.Println("[!!] 讀不到小工具資料 ai-usage.json：" + err.Error())
		return 1
	}
	age := max(0.0, now.Sub(generated).Minutes())
	mark := "[OK] "
	if age >= 12 {
		mark = "[!!] "
	}
	fmt.Printf("%s小工具資料 ai-usage.json：%d 分鐘前更新（Claude 近 30 天 %d 次回覆）\n", mark, int(age), d.Last30.Replies)
	percents := func(ls []limit) string {
		var parts []string
		for _, x := range ls {
			parts = append(parts, fmt.Sprintf("%s %d%%", x.Label, x.Percent))
		}
		return strings.Join(parts, "、")
	}
	if len(d.Limits) > 0 {
		fmt.Println("[OK] Claude 額度：" + percents(d.Limits))
		if mins := limitCacheAgeMin(d.Limits, generated); mins > 0 {
			fmt.Printf("[--] Claude 額度沿用 %d 分鐘前的快取（上次查詢失敗）\n", mins)
		}
	} else {
		fmt.Println("[--] 這次沒讀到 Claude 額度（見上方 claude CLI 項目）")
	}
	var read, failed, cachedMsgs []string
	for _, o := range d.Others {
		if len(o.Limits) == 0 {
			failed = append(failed, o.Name)
			continue
		}
		name := o.Name
		if o.Models != nil {
			name += " " + *o.Models
		}
		read = append(read, name+" "+percents(o.Limits))
		if mins := limitCacheAgeMin(o.Limits, generated); mins > 0 {
			cachedMsgs = append(cachedMsgs, fmt.Sprintf("[--] %s 額度沿用 %d 分鐘前的快取（上次查詢失敗）", name, mins))
		}
	}
	if len(read) > 0 {
		fmt.Println("[OK] 其他方案額度：" + strings.Join(read, "；"))
	}
	for _, msg := range cachedMsgs {
		fmt.Println(msg)
	}
	for _, name := range failed {
		fmt.Printf("[--] %s 這次沒讀到額度\n", name)
	}
	switch c := d.Codex; {
	case c == nil:
	case len(c.Daily) == 0:
		fmt.Println("[OK] Codex 用量：還沒有紀錄")
	default:
		var total float64
		for _, x := range c.Daily[max(0, len(c.Daily)-30):] {
			n, _ := x[1].(float64)
			total += n
		}
		last, _ := c.Daily[len(c.Daily)-1][0].(string)
		day, _ := time.Parse(dateLayout, last)
		fmt.Printf("[OK] Codex 用量：近 30 天 %s token（統計到 %s）\n", largeCount(total), day.Format("1/2"))
	}
	switch a := d.Antigravity; {
	case a == nil:
	case len(a.Daily) == 0:
		fmt.Println("[OK] Antigravity 用量：還沒有紀錄")
	default:
		fmt.Printf("[OK] Antigravity 用量：近 30 天 %s token（實際 %s，今天 %s）\n",
			largeCount(float64(a.Last30.Total)), largeCount(float64(a.Last30.Actual)), largeCount(float64(a.Today.Total)))
	}
	if d.Costs.Prices.Error != nil && *d.Costs.Prices.Error != "" {
		fmt.Printf("[--] Claude 牌價更新失敗（目前使用 %s）：%s\n", priceSourceLabel(d.Costs.Prices.Source), *d.Costs.Prices.Error)
	}
	if d.Antigravity != nil && d.Antigravity.Costs.Prices.Error != nil && *d.Antigravity.Costs.Prices.Error != "" {
		fmt.Printf("[--] Antigravity 牌價更新失敗（目前使用 %s）：%s\n", priceSourceLabel(d.Antigravity.Costs.Prices.Source), *d.Antigravity.Costs.Prices.Error)
	}
	if age >= 12 {
		return 1
	}
	return 0
}

func priceSourceLabel(src string) string {
	if src == "official" {
		return "上次快取"
	}
	return "內建牌價"
}

// largeCount writes n the way Chinese counts large numbers: "1.2 億", "226 萬".
func largeCount(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f 億", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f 萬", n/1e4)
	}
	return fmt.Sprintf("%.0f", n)
}
