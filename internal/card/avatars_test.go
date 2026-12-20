package card

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
)

func avatarPNG(t *testing.T, width, height int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMixedAvatarResponses(t *testing.T) {
	pic := avatarPNG(t, 160, 120, color.NRGBA{R: 0xea, G: 0x61, B: 0x25, A: 255})
	transparent := avatarPNG(t, 24, 24, color.NRGBA{})
	var hits atomic.Int64
	slowStarted := make(chan struct{})
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Query().Get("nk") {
		case "9000001":
			_, _ = w.Write(pic)
		case "9000002":
			http.Error(w, "missing", http.StatusNotFound)
		case "9000003":
			_, _ = io.WriteString(w, "<html>not an image</html>")
		case "9000004":
			close(slowStarted)
			<-r.Context().Done()
		case "9000005":
			_, _ = w.Write(transparent)
		case "9000006":
			_, _ = w.Write(pic[:len(pic)/2])
		case "9000007":
			_, _ = w.Write(make([]byte, avatarMaxBytes+1))
		default:
			t.Error("unexpected lookup")
		}
	}))
	defer mock.Close()
	fetcher := avatarFetcher{endpoint: mock.URL, client: mock.Client(), slots: make(chan struct{}, 12)}
	entries := []rank.Entry{
		{Member: "9000001", Name: "正常头像", Rank: 1, Count: 987},
		{Member: "9000002", Name: "头像不存在", Rank: 2, Count: 723},
		{Member: "9000003", Name: "格式错误", Rank: 3, Count: 510},
		{Member: "9000004", Name: "加载超时", Rank: 4, Count: 457},
		{Member: "9000005", Name: "全透明", Rank: 5, Count: 109},
		{Member: "9000006", Name: "半张图", Rank: 6, Count: 104},
		{Member: "9000007", Name: "超大响应", Rank: 7, Count: 103},
		{Member: "invalid&extra=value", Name: "本地成员", Rank: 8, Count: 102},
	}
	ctx, cancel := context.WithTimeout(t.Context(), 600*time.Millisecond)
	defer cancel()
	avatars := fetcher.load(ctx, append(append([]rank.Entry(nil), entries...), entries[0]))
	select {
	case <-slowStarted:
	default:
		t.Fatal("slow lookup did not reach the test server")
	}
	if len(avatars) != 1 || avatars[entries[0].Member] == "" || hits.Load() != 7 {
		t.Fatalf("good avatar should survive while other failures are isolated: %d results, %d requests", len(avatars), hits.Load())
	}
	encoded, ok := strings.CutPrefix(string(avatars[entries[0].Member]), "data:image/png;base64,")
	data, err := base64.StdEncoding.DecodeString(encoded)
	if !ok || err != nil {
		t.Fatalf("unexpected inline image: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Size() != image.Pt(100, 100) {
		t.Fatalf("expected a decodable square thumbnail: %v", err)
	}
	for _, theme := range []string{"naiwa", "p5", "miku", "bubble", "shan", "pig", "whale", "tushan", "minimal", "trial"} {
		t.Run(theme, func(t *testing.T) {
			req := Request(theme, "今日发言榜", "群成员", rank.Window{}, entries, avatars)
			var b strings.Builder
			if err := req.Template.Execute(&b, req.Data); err != nil {
				t.Fatal(err)
			}
			html := b.String()
			if strings.Count(html, `<img src="data:image/png;base64,`+encoded+`" alt="">`) != 1 || strings.Contains(html, "ZgotmplZ") || strings.Contains(html, "9000001") || strings.Contains(html, qqAvatarEndpoint) {
				t.Fatal("the renderer should receive exactly one validated avatar and no remote links or IDs")
			}
			if strings.Contains(html, "<symbol ") || strings.Contains(html, "<use ") && theme != "miku" {
				t.Fatal("Blitz cannot resolve symbols defined in separate SVG elements")
			}
			if theme == "naiwa" && strings.Count(html, `data-icon="seal"`) != len(entries)-1 {
				t.Fatal("every failed avatar must have a visible seal")
			}
			if theme == "pig" && strings.Count(html, `class="piglet"`) != len(entries)-1 {
				t.Fatal("each missing avatar should have a piglet")
			}
			for _, e := range entries {
				if !strings.Contains(html, e.Name) {
					t.Fatal("missing member", e.Name)
				}
			}
		})
	}
}

func TestOversizeAvatarDimensions(t *testing.T) {
	if got := inlineAvatar(avatarPNG(t, 1, avatarMaxSide+1, color.NRGBA{A: 255})); got != "" {
		t.Fatal("unexpected oversized avatar")
	}
}
