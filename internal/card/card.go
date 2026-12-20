// Package card builds the HTML leaderboard for Core's HTML rendering service.
package card

import (
	"embed"
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/render"
	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
)

//go:embed assets
var assets embed.FS

//go:embed board.html
var markup string

//go:embed miku
var mikuAssets embed.FS

//go:embed miku.html
var mikuMarkup string

//go:embed shan
var shanAssets embed.FS

//go:embed shan.html
var shanMarkup string

//go:embed pig
var pigAssets embed.FS

//go:embed pig.html
var pigMarkup string

//go:embed whale
var whaleAssets embed.FS

//go:embed whale.html
var whaleMarkup string

//go:embed tushan
var tushanAssets embed.FS

//go:embed tushan.html
var tushanMarkup string

//go:embed minimal
var minimalAssets embed.FS

//go:embed minimal.html
var minimalMarkup string

//go:embed trial
var trialAssets embed.FS

//go:embed trial.html
var trialMarkup string

var minimalBoard = template.Must(template.New("minimal").Parse(minimalMarkup))
var trialBoard = template.Must(template.New("trial").Parse(trialMarkup))
var whaleBoard = template.Must(template.New("whale").Parse(whaleMarkup))
var tushanBoard = template.Must(template.New("tushan").Parse(tushanMarkup))
var pigBoard = template.Must(template.New("pig").Parse(pigMarkup))
var shanBoard = template.Must(template.New("shan").Parse(shanMarkup))
var mikuBoard = template.Must(template.New("miku").Parse(mikuMarkup))
var board = template.Must(template.New("board").Parse(markup))

type page struct {
	Lang, Title, Period, Date string
	Letters                   []string
	Rows                      []row
	Digits                    int
}

type row struct {
	Rank, Size  int
	Name, Count string
	Avatar      template.URL
	Percent     float64
}

// Estimate advance in tenths of an em. CSS ellipsis handles wider glyphs
// and full emoji clusters without splitting the original string.
func nameWidth(name string) int {
	units := 0
	for _, c := range name {
		if c < 128 {
			units += 6
		} else {
			units += 10
		}
	}
	return max(1, units)
}

func Request(theme, title, unnamed string, window rank.Window, entries []rank.Entry, avatars Avatars) render.Request {
	p := page{Title: title, Lang: "zh-CN", Period: strings.TrimSuffix(title, "发言榜"), Letters: []string{"发", "言", "榜"}}
	if p.Period == title {
		p.Lang, p.Period, p.Letters = "en", strings.TrimSuffix(title, " activity"), []string{"R", "A", "N", "K"}
	}
	if !window.Start.IsZero() {
		p.Date = window.Start.Format("01/02")
		if end := window.End.AddDate(0, 0, -1); !window.Start.Equal(end) {
			p.Date += " – " + end.Format("01/02")
		}
	}
	for _, e := range entries {
		item := row{Name: e.Name, Rank: e.Rank, Count: strconv.FormatInt(e.Count, 10), Percent: 100 * float64(e.Count) / float64(max(1, entries[0].Count))}
		if item.Name == "" {
			item.Name = unnamed
		}
		item.Avatar = avatars[e.Member]
		size := 64
		switch e.Rank {
		case 1:
			size = 86
		case 2:
			size = 76
		case 3:
			size = 70
		}
		item.Size = min(size, 475/len(item.Count))
		p.Digits = max(p.Digits, 130, (item.Size*55/100+1)*len(item.Count))
		p.Rows = append(p.Rows, item)
	}
	req := render.Request{Template: board, Data: p, Assets: assets, Options: render.Options{
		ViewportWidth: 960, ViewportHeight: 640, Selector: "main", ResourceTimeout: 4 * time.Second, Format: render.JPEG, JPEGQuality: 95,
	}}
	switch theme {
	case "minimal":
		req.Template, req.Assets = minimalBoard, minimalAssets
	case "trial":
		req.Template, req.Assets = trialBoard, trialAssets
	case "whale":
		req.Template, req.Assets = whaleBoard, whaleAssets
	case "tushan":
		req.Template, req.Assets = tushanBoard, tushanAssets
	case "pig":
		p.Letters = strings.Split(title, "")
		req.Template, req.Assets, req.Data = pigBoard, pigAssets, p
	case "bubble":
		req.Template, req.Assets, req.Data = bubbleBoard, bubbleAssets, bubble(p)
	case "shan":
		req.Template, req.Assets = shanBoard, shanAssets
	case "miku":
		req.Template, req.Assets = mikuBoard, mikuAssets
	case "naiwa":
		req.Template, req.Assets, req.Data = naiwaBoard, naiwaAssets, poster(p)
		req.Options.ViewportWidth = 1024
	}
	return req
}
