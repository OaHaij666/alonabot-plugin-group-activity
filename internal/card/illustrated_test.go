package card

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
)

func TestIllustratedBoards(t *testing.T) {
	for _, tc := range []struct {
		theme, fallback, badge string
		badgeCount             int
		assets                 []string
	}{
		{"whale", `data-icon="fish"`, `data-icon="bowl"`, 3, []string{"issue.css", "desk.webp", "shock.webp", "bowl.webp", "full.webp", "Baloo2-ExtraBold.ttf"}},
		{"tushan", `data-icon="fox"`, `data-icon="knot"`, 3, []string{"silk.css", "sisters.webp", "tree.webp", "brocade.svg", "paper.jpg", "brush.ttf"}},
		{"trial", `data-icon="moth"`, `data-icon="sigil"`, 3, []string{"record.css", "ema.webp", "tribunal.svg", "page.webp", "ink.webp"}},
		{"minimal", `<svg viewBox="0 0 64 64"`, `style="width:100%"`, 2, []string{"space.css", "Inter.ttf", "OFL.txt"}},
	} {
		t.Run(tc.theme, func(t *testing.T) {
			entries := []rank.Entry{{Rank: 1, Member: "12345678", Name: "<A&B>", Count: 9223372036854775807}, {Rank: 1, Count: 9223372036854775807}, {Rank: 3, Count: 84}}
			for i := 4; i <= 20; i++ {
				entries = append(entries, rank.Entry{Rank: i, Name: fmt.Sprintf("Member %02d", i), Count: int64(80 - i)})
			}
			req := Request(tc.theme, "All-time activity", "Unnamed", rank.Window{}, entries, testAvatars(true))
			for _, file := range tc.assets {
				f, err := req.Assets.Open(tc.theme + "/" + file)
				if err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
			var b strings.Builder
			if err := req.Template.Execute(&b, req.Data); err != nil {
				t.Fatal(err)
			}
			body := b.String()
			for _, s := range []string{"<time>", "<small>条", "ZgotmplZ", "12345678", "qlogo.cn", "<A&B>"} {
				if strings.Contains(body, s) {
					t.Errorf("unexpected %q", s)
				}
			}
			for s, n := range map[string]int{`data-rank="`: 20, `data-rank="1"`: 2, `data-rank="2"`: 0, tc.fallback: 19, tc.badge: tc.badgeCount, "&lt;A&amp;B&gt;": 1, "9223372036854775807": 2, "Unnamed": 2} {
				if strings.Count(body, s) != n {
					t.Errorf("expected %d occurrences of %q", n, s)
				}
			}
		})
	}
}

func TestWhaleDialogue(t *testing.T) {
	for _, tc := range []struct {
		count int64
		tie   bool
		text  string
	}{
		{1, false, "能开饭了"}, {386, false, "<b>386</b>"}, {10000, false, "不酸吗"}, {10, true, "并列第一"},
	} {
		entries := []rank.Entry{{Rank: 1, Count: tc.count}}
		if tc.tie {
			entries = append(entries, entries[0])
		}
		req := Request("whale", "上周发言榜", "成员", rank.LastWeek.Window(time.Now()), entries, nil)
		var b strings.Builder
		if err := req.Template.Execute(&b, req.Data); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), tc.text) || !strings.Contains(b.String(), "<time>") {
			t.Errorf("missing dialogue or dates: %v", tc)
		}
	}
}
