package card

import (
	"embed"
	"html/template"
)

//go:embed bubble
var bubbleAssets embed.FS

//go:embed bubble.html
var bubbleMarkup string

var bubbleBoard = template.Must(template.New("bubble").Funcs(template.FuncMap{"nameWidth": nameWidth}).Parse(bubbleMarkup))

type bubblePage struct {
	page
	Podium []row
}

func bubble(p page) bubblePage {
	b := bubblePage{page: p}
	// Never split a tie across the podium and list, or assign equal scores
	// different heights. Use full-width rows if the podium would hide names.
	if len(p.Rows) < 3 || (len(p.Rows) > 3 && p.Rows[3].Rank <= 3) {
		return b
	}
	for i, r := range p.Rows[:3] {
		if r.Rank != i+1 || nameWidth(r.Name) > 90 || len(r.Count) > 12 {
			return b
		}
	}
	b.Podium, b.Rows = p.Rows[:3], p.Rows[3:]
	return b
}
