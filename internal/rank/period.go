// Package rank maintains per-group message counts and produces leaderboard data.
package rank

import (
	"strings"
	"time"
	_ "time/tzdata"
)

const Zone = "Asia/Shanghai"

var location = func() *time.Location {
	loc, err := time.LoadLocation(Zone)
	if err != nil {
		panic(err) // The zone database is embedded in the executable.
	}
	return loc
}()

func Local(t time.Time) time.Time { return t.In(location) }

type Period string

const (
	Today     Period = "today"
	Yesterday Period = "yesterday"
	ThisWeek  Period = "this_week"
	LastWeek  Period = "last_week"
	ThisMonth Period = "this_month"
	LastMonth Period = "last_month"
	Total     Period = "total"
)

func ParsePeriod(text string) (Period, bool) {
	switch strings.ToLower(strings.Join(strings.Fields(text), " ")) {
	case "发言榜", "今日发言榜", "今天发言榜", "今日", "今天", "today", "发言排行":
		return Today, true
	case "昨日发言榜", "昨天发言榜", "昨日", "昨天", "yesterday":
		return Yesterday, true
	case "本周发言榜", "本周", "this week", "this_week":
		return ThisWeek, true
	case "上周发言榜", "上周", "last week", "last_week":
		return LastWeek, true
	case "本月发言榜", "本月发言帮", "本月", "this month", "this_month":
		return ThisMonth, true
	case "上月发言榜", "上月", "last month", "last_month":
		return LastMonth, true
	case "总发言榜", "总榜", "总计", "全部", "total", "all":
		return Total, true
	default:
		return "", false
	}
}

func (p Period) Valid() bool {
	switch p {
	case Today, Yesterday, ThisWeek, LastWeek, ThisMonth, LastMonth, Total:
		return true
	}
	return false
}

// Window is a half-open range of dates. Total has no lower or upper bound.
type Window struct{ Start, End time.Time }

func (p Period) Window(now time.Time) Window {
	now = Local(now)
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, location)
	week := today.AddDate(0, 0, -(int(now.Weekday())+6)%7)
	month := time.Date(y, m, 1, 0, 0, 0, 0, location)
	switch p {
	case Today:
		return Window{today, today.AddDate(0, 0, 1)}
	case Yesterday:
		return Window{today.AddDate(0, 0, -1), today}
	case ThisWeek:
		return Window{week, week.AddDate(0, 0, 7)}
	case LastWeek:
		return Window{week.AddDate(0, 0, -7), week}
	case ThisMonth:
		return Window{month, month.AddDate(0, 1, 0)}
	case LastMonth:
		return Window{month.AddDate(0, -1, 0), month}
	default:
		return Window{}
	}
}

func dayKey(t time.Time) int {
	y, m, d := Local(t).Date()
	return y*10000 + int(m)*100 + d
}
