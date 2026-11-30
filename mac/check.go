package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// check reports on a claude-usage.json for doctor.sh, one [OK] / [!!] / [--] line per item, and returns the exit
// code: 1 when the data is 12 minutes old or more, or cannot be read. It only reads the file: only the LaunchAgent
// may write it.
func check(path string, now time.Time) int {
	var d struct {
		Generated string `json:"generated"`
		Last30    struct {
			Replies int64 `json:"replies"`
		} `json:"last30"`
		Limits []struct {
			Label   string `json:"label"`
			Percent int    `json:"percent"`
		} `json:"limits"`
		Heartbeat map[string]any `json:"heartbeat"`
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
		fmt.Println("[!!] 讀不到小工具資料 claude-usage.json：" + err.Error())
		return 1
	}
	age := now.Sub(generated).Minutes()
	mark := "[OK] "
	if age >= 12 {
		mark = "[!!] "
	}
	fmt.Printf("%s小工具資料 claude-usage.json：%d 分鐘前更新（近 30 天 %d 次回覆）\n", mark, int(age), d.Last30.Replies)
	if len(d.Limits) > 0 {
		var parts []string
		for _, x := range d.Limits {
			parts = append(parts, fmt.Sprintf("%s %d%%", x.Label, x.Percent))
		}
		fmt.Println("[OK] 額度：" + strings.Join(parts, "、"))
	} else {
		fmt.Println("[--] 這次沒讀到額度（見上方 claude CLI 項目）")
	}
	if hb := d.Heartbeat; len(hb) > 0 {
		say := func(key, yes, no string) string {
			if v, _ := hb[key].(bool); v {
				return yes
			}
			return no
		}
		fmt.Printf("[OK] 心跳：Claude %s、Remote Control %s、網路 %s\n",
			say("app_running", "開著", "沒開"), say("rc_serve", "服務中", "關著"), say("online", "正常", "不通"))
	}
	if age >= 12 {
		return 1
	}
	return 0
}
