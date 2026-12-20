package bot

import (
	"testing"

	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
)

func TestQueryPeriod(t *testing.T) {
	for text, want := range map[string]rank.Period{
		"今日发言榜": rank.Today, "昨日发言榜": rank.Yesterday,
		"本周发言榜": rank.ThisWeek, "上周发言榜": rank.LastWeek,
		"本月发言榜": rank.ThisMonth, "上月发言榜": rank.LastMonth, "总发言榜": rank.Total,
	} {
		if _, ok := queryPeriod(message.Chain{message.Text(text)}, "bot"); ok {
			t.Errorf("bare query matched: %s", text)
		}
		for _, chain := range []message.Chain{
			{message.Mention("bot"), message.Text(text)},
			{message.Mention("bot"), message.Text("  " + text + "\n")},
		} {
			if got, ok := queryPeriod(chain, "bot"); !ok || got != want {
				t.Errorf("%v: got %s (%t), want %s", chain, got, ok, want)
			}
		}
	}
	for _, chain := range []message.Chain{
		{message.Text("今天")}, {message.Text("本月")}, {message.Text("总榜")},
		{message.Text("帮我看看今日发言榜")}, {message.Text("昨日发言榜怎么查")},
		{message.Mention("someone-else"), message.Text("今日发言榜")},
		{message.Mention("bot"), message.Text("解释一下今日发言榜")},
		{message.Mention("bot"), message.Text("今日发言榜"), message.Mention("someone-else")},
	} {
		if _, ok := queryPeriod(chain, "bot"); ok {
			t.Errorf("incorrect match: %v", chain)
		}
	}
}

func TestParseSchedule(t *testing.T) {
	for _, test := range []struct {
		input, cron, frequency string
		period                 rank.Period
	}{
		{"每天 09:00", "0 9 * * *", "daily", rank.Yesterday},
		{"每周一 8:30", "30 8 * * 1", "weekly", rank.LastWeek},
		{"每月1日 00:00", "0 0 1 * *", "monthly", rank.LastMonth},
		{"weekly 12:34 this month", "34 12 * * 1", "weekly", rank.ThisMonth},
		{"20:05 总榜", "5 20 * * *", "daily", rank.Total},
	} {
		args, cron, ok := parseSchedule(test.input)
		if !ok || args.Period != string(test.period) || args.Frequency != test.frequency || cron != test.cron {
			t.Errorf("%s: got %+v, %s, %t", test.input, args, cron, ok)
		}
	}
	for _, invalid := range []string{"", "weekly", "每天 24:00", "月初 15:00", "每周一 15:60", "00:00 unknown"} {
		if _, _, ok := parseSchedule(invalid); ok {
			t.Errorf("accepted %q", invalid)
		}
	}
}
