package card

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/render"
	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
)

func testAvatars(enabled bool) Avatars {
	if !enabled {
		return nil
	}
	return Avatars{"12345678": "data:image/png;base64,test"}
}

func TestCard(t *testing.T) {
	entries := []rank.Entry{
		{Member: "12345678", Rank: 1, Name: `<i>A&B</i>`, Count: 300},
		{Member: "not-a-qq-id", Rank: 1, Name: "", Count: 300},
		{Member: "nonqq", Rank: 3, Name: "夜航星", Count: 75},
	}
	window := rank.LastWeek.Window(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	for _, avatars := range []bool{false, true} {
		req := Request("p5", "上周发言榜", "未命名成员", window, entries, testAvatars(avatars))
		if req.Engine != "" || req.Options.Format != render.JPEG || req.Options.Selector != "main" {
			t.Fatal("expected a full card screenshot")
		}
		var b strings.Builder
		if err := req.Template.Execute(&b, req.Data); err != nil {
			t.Fatal(err)
		}
		html := b.String()
		for _, s := range []string{"12/07 – 12/13", "&lt;i&gt;A&amp;B&lt;/i&gt;", "未命名成员", "width:25%", `class="third"`} {
			if !strings.Contains(html, s) {
				t.Errorf("missing %q", s)
			}
		}
		if strings.Count(html, `class="winner"`) != 2 || strings.Contains(html, "ZgotmplZ") || strings.Contains(html, "not-a-qq-id") {
			t.Fatal("unexpected rank markup or user data")
		}
		if strings.Contains(html, `src="data:image/png;base64,`) != avatars || strings.Contains(html, "12345678") {
			t.Fatal("avatar preference ignored")
		}
	}
}

func TestPodiumTies(t *testing.T) {
	entries := []rank.Entry{{Rank: 1, Count: 90}, {Rank: 2, Count: 80}, {Rank: 2, Count: 80}, {Rank: 4, Count: 50}}
	req := Request("p5", "总发言榜", "", rank.Window{}, entries, nil)
	var b strings.Builder
	if err := req.Template.Execute(&b, req.Data); err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.String(), `class="second"`) != 2 || strings.Contains(b.String(), `class="third"`) {
		t.Fatal("expected two runners-up and no third place")
	}
	rows := req.Data.(page).Rows
	if !(rows[0].Size > rows[1].Size && rows[1].Size == rows[2].Size && rows[2].Size > rows[3].Size) {
		t.Fatal(rows)
	}
}

func TestMikuTheme(t *testing.T) {
	entries := []rank.Entry{{Name: "<name>", Count: 50, Rank: 1}, {Name: "B", Count: 20, Rank: 2}, {Name: "C", Count: 20, Rank: 2}}
	for _, theme := range []string{"miku", "p5", ""} {
		req := Request(theme, "今日发言榜", "", rank.Today.Window(time.Now()), entries, nil)
		var b strings.Builder
		if err := req.Template.Execute(&b, req.Data); err != nil {
			t.Fatal(err)
		}
		body := b.String()
		_, err := req.Assets.Open("miku/singer.webp")
		if (err == nil) != (theme == "miku") || !strings.Contains(body, "&lt;name&gt;") {
			t.Fatal("theme asset isolation or escaping failed")
		}
		if theme == "miku" && (strings.Count(body, `data-rank="2"`) != 2 || !strings.Contains(body, "miku/singer.webp") || strings.Contains(body, "ZgotmplZ")) {
			t.Fatal("unexpected music board")
		}
	}
}

func TestPigTheme(t *testing.T) {
	entries := []rank.Entry{
		{Rank: 1, Name: "<A&B>", Count: 125},
		{Rank: 1, Count: 125},
		{Rank: 3, Name: "C", Count: 60},
		{Rank: 4, Name: "D", Count: 12},
	}
	week := rank.LastWeek.Window(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	req := Request("pig", "上周发言榜", "未命名成员", week, entries, nil)
	for _, name := range []string{"pig/farm.css", "pig/farm.svg", "pig/nap.svg", "pig/meadow.svg", "pig/timber.svg", "pig/Baloo2-ExtraBold.ttf", "pig/OFL.txt"} {
		if _, err := req.Assets.Open(name); err != nil {
			t.Fatal(err)
		}
	}
	var html strings.Builder
	if err := req.Template.Execute(&html, req.Data); err != nil {
		t.Fatal(err)
	}
	body := html.String()
	for _, text := range []string{"12/07 – 12/13", "&lt;A&amp;B&gt;", "未命名成员", `data-rank="3"`, `<b>4</b>`} {
		if !strings.Contains(body, text) {
			t.Errorf("missing %q", text)
		}
	}
	if strings.Count(body, `data-rank="1"`) != 2 || strings.Count(body, `class="apple"`) != 3 || strings.Count(body, `class="piglet"`) != 4 {
		t.Fatal("bad tied badges or local portraits")
	}
}

func TestPigTitles(t *testing.T) {
	for _, title := range []string{"今日发言榜", "昨日发言榜", "本周发言榜", "上周发言榜", "本月发言榜", "上月发言榜", "总发言榜", "All-time activity"} {
		req := Request("pig", title, "", rank.Window{}, []rank.Entry{{Rank: 1, Name: "A", Count: 9223372036854775807}}, nil)
		var html strings.Builder
		if err := req.Template.Execute(&html, req.Data); err != nil {
			t.Fatal(err)
		}
		body := html.String()
		if strings.Contains(body, "ZgotmplZ") || strings.Contains(body, "<time>") || !strings.Contains(body, "9223372036854775807") {
			t.Fatalf("unexpected markup for %s", title)
		}
		if title == "All-time activity" {
			if strings.Contains(body, "data-glyph=") || strings.Contains(body, "条") || !strings.Contains(body, title) {
				t.Fatal("unexpected English title or unit")
			}
			continue
		}
		heading, _, _ := strings.Cut(body, "</h1>")
		if strings.Contains(body, "<use ") || strings.Count(heading, `<path d="`) != 3*len([]rune(title)) {
			t.Fatal("brush letters must include local paths for shadow, outline and ink")
		}
		for _, glyph := range title {
			if !strings.Contains(body, fmt.Sprintf(`data-glyph="%c"`, glyph)) {
				t.Errorf("title %s missing hand-drawn glyph %c", title, glyph)
			}
		}
	}
}

func TestBubblePodium(t *testing.T) {
	for _, tc := range []struct {
		ranks  []int
		podium bool
	}{
		{[]int{1}, false},
		{[]int{1, 2}, false},
		{[]int{1, 2, 3}, true},
		{[]int{1, 1, 3}, false},
		{[]int{1, 2, 2}, false},
		{[]int{1, 2, 3, 3}, false},
		{[]int{1, 2, 3, 4, 4}, true},
	} {
		var entries []rank.Entry
		for i, r := range tc.ranks {
			entries = append(entries, rank.Entry{Rank: r, Name: fmt.Sprintf("<%d>", i), Member: "12345678", Count: int64(125 - 25*r)})
		}
		req := Request("bubble", "今日发言榜", "", rank.Window{}, entries, nil)
		var html strings.Builder
		if err := req.Template.Execute(&html, req.Data); err != nil {
			t.Fatal(err)
		}
		body := html.String()
		if strings.Contains(body, `class="podium"`) != tc.podium || strings.Contains(body, `class="list"`) != (!tc.podium || len(entries) > 3) {
			t.Errorf("wrong bubble layout for %v", tc.ranks)
		}
		if strings.Contains(body, "12345678") || strings.Contains(body, "qlogo.cn") || strings.Contains(body, "ZgotmplZ") {
			t.Fatal("unsafe markup or leaked member ID")
		}
		for i, r := range tc.ranks {
			if strings.Count(body, fmt.Sprintf("&lt;%d&gt;", i)) != 1 || !strings.Contains(body, fmt.Sprintf(`data-rank="%d"`, r)) {
				t.Errorf("missing or duplicate member %d for %v", i, tc.ranks)
			}
		}
		if tc.podium && len(entries) > 3 && strings.Count(body, "width:25%") != 2 {
			t.Fatal("bars must use first place as the reference, not fourth")
		}
	}
}

func TestBubbleWideValues(t *testing.T) {
	for _, first := range []rank.Entry{
		{Rank: 1, Name: strings.Repeat("山", 20), Count: 50},
		{Rank: 1, Name: "A", Count: 9223372036854775807},
	} {
		entries := []rank.Entry{first, {Rank: 2, Member: "12345678", Count: 10}, {Rank: 3, Count: 5}}
		req := Request("bubble", "All-time activity", "Unnamed", rank.Window{}, entries, testAvatars(true))
		var html strings.Builder
		if err := req.Template.Execute(&html, req.Data); err != nil {
			t.Fatal(err)
		}
		body := html.String()
		if strings.Contains(body, `class="podium"`) || strings.Contains(body, "条") || strings.Contains(body, "<time>") || strings.Count(body, `src="data:image/png;base64,`) != 1 {
			t.Fatal("unexpected English full-width layout")
		}
		for _, asset := range []string{"bubble/board.css", "bubble/chat.svg", "bubble/crown.svg"} {
			if _, err := req.Assets.Open(asset); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestShanTheme(t *testing.T) {
	entries := []rank.Entry{
		{Member: "12345678", Name: "<A&B>", Rank: 1, Count: 9223372036854775807},
		{Member: "local-only", Name: "小满", Rank: 2, Count: 53},
		{Member: "23456789", Rank: 2, Count: 53},
	}
	week := rank.LastWeek.Window(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	for _, tc := range []struct {
		title   string
		window  rank.Window
		avatars bool
	}{
		{"上周发言榜", week, false},
		{"All-time activity", rank.Window{}, true},
	} {
		req := Request("shan", tc.title, "未命名成员", tc.window, entries, testAvatars(tc.avatars))
		for _, name := range []string{"shan/lake.css", "shan/lake.webp", "shan/seal.png"} {
			if _, err := req.Assets.Open(name); err != nil {
				t.Fatal(err)
			}
		}
		var html strings.Builder
		if err := req.Template.Execute(&html, req.Data); err != nil {
			t.Fatal(err)
		}
		body := html.String()
		for _, s := range []string{tc.title, "shan/lake.css", "&lt;A&amp;B&gt;", "未命名成员", "9223372036854775807"} {
			if !strings.Contains(body, s) {
				t.Errorf("missing %q", s)
			}
		}
		if strings.Count(body, `data-rank="2"`) != 2 || strings.Contains(body, "ZgotmplZ") || strings.Contains(body, "local-only") {
			t.Fatal("invalid rank or unsafe markup")
		}
		if strings.Contains(body, `src="data:image/png;base64,`) != tc.avatars || strings.Contains(body, "12345678") {
			t.Fatal("avatar preference ignored")
		}
		if strings.Count(body, `<i></i><span>2</span>`) != 2 {
			t.Fatal("both runners-up must have a visible numeral above the seal")
		}
		if strings.Contains(body, `class="portrait"`) != tc.avatars || strings.Contains(body, `class="no-avatars"`) == tc.avatars {
			t.Fatal("expected a portrait column only when some avatars are available")
		}
		if tc.window.Start.IsZero() {
			if strings.Contains(body, "<time>") || strings.Contains(body, "条") {
				t.Fatal("unexpected date or Chinese units on English all-time card")
			}
		} else if !strings.Contains(body, "12/07 – 12/13") || strings.Count(body, "<small>条</small>") != len(entries) {
			t.Fatal("missing week or message units")
		}
	}
}

func TestNaiwaCast(t *testing.T) {
	var entries []rank.Entry
	for n := 1; n <= 20; n++ {
		entries = append(entries, rank.Entry{Member: fmt.Sprint(9000000 + n), Name: fmt.Sprintf("<actor%02d>", n), Rank: 1, Count: 100})
		req := Request("naiwa", "今日发言榜", "", rank.Window{}, entries, nil)
		var html strings.Builder
		if err := req.Template.Execute(&html, req.Data); err != nil {
			t.Fatal(err)
		}
		body := html.String()
		if strings.Count(body, `data-rank="1"`) != min(n, 10) || strings.Count(body, "<li>") != max(n-10, 0) || strings.Contains(body, `class="scene extended"`) != (n > 6) {
			t.Fatalf("wrong number of roles or credits for %d tied members", n)
		}
		if strings.Contains(body, "9000001") || strings.Contains(body, "ZgotmplZ") || strings.Contains(body, "qlogo.cn") {
			t.Fatal("unexpected member ID, unsafe value or external avatar")
		}
		seen := map[string]bool{}
		for _, a := range req.Data.(film).Cast {
			if seen[a.Slot] {
				t.Fatal("overlapping actor", a.Slot)
			}
			seen[a.Slot] = true
		}
		for i := 1; i <= n; i++ {
			if strings.Count(body, fmt.Sprintf("&lt;actor%02d&gt;", i)) != 1 {
				t.Fatalf("member %d not shown exactly once", i)
			}
		}
	}
}

func TestNaiwaLongName(t *testing.T) {
	entries := []rank.Entry{{Member: "12345678", Name: strings.Repeat("星", 24), Rank: 1, Count: 9223372036854775807}}
	req := Request("naiwa", "All-time activity", "", rank.Window{}, entries, testAvatars(true))
	a := req.Data.(film).Cast[0]
	if a.NameSize != 25 || a.CountSize >= 35 || a.Role != "Naiwa King" || a.Avatar != testAvatars(true)["12345678"] {
		t.Fatalf("unexpected actor: %+v", a)
	}
}

func TestTotalAndLongCounts(t *testing.T) {
	req := Request("p5", "总发言榜", "", rank.Window{}, []rank.Entry{{Name: "A", Count: 9999999999, Rank: 1}}, nil)
	p := req.Data.(page)
	if p.Date != "" || p.Period != "总" || p.Rows[0].Size >= 64 || p.Rows[0].Count != "9999999999" {
		t.Fatal(p)
	}
}
