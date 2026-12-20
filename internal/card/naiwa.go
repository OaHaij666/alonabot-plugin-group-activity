package card

import (
	"embed"
	"html/template"
)

//go:embed naiwa
var naiwaAssets embed.FS

//go:embed naiwa.html
var naiwaMarkup string

var naiwaBoard = template.Must(template.New("naiwa").Parse(naiwaMarkup))

// Slots follow the artwork, not the displayed rank: tied members must never
// overwrite each other's lettering or spill past the ten illustrated parts.
var parts = [...]struct{ slot, zh, en string }{
	{"king", "奶娃国王", "Naiwa King"},
	{"marshal", "王庭统帅", "Marshal"},
	{"frost", "寒霜国师", "Frost Sage"},
	{"knight", "银甲骑士", "Silver Knight"},
	{"jester", "宫廷戏师", "Court Jester"},
	{"fire", "赤焰术士", "Pyromancer"},
	{"archer", "森林弓手", "Archer"},
	{"hero", "破晓战士", "Dawn Warrior"},
	{"healer", "圣光牧师", "Healer"},
	{"mage", "星夜法师", "Star Mage"},
}

type actor struct {
	row
	Slot, Role          string
	NameSize, CountSize int
}

type film struct {
	Lang, Title, Date string
	Extended          bool
	Cast              []actor
	Credits           []row
}

func poster(p page) film {
	n := min(len(parts), len(p.Rows))
	const courtSize = 6
	f := film{Lang: p.Lang, Title: p.Title, Date: p.Date, Extended: n > courtSize, Credits: p.Rows[n:]}
	for i, r := range p.Rows[:n] {
		part := parts[i]
		role := part.zh
		if p.Lang == "en" {
			role = part.en
		}
		width, size, count := 237, 35, 32
		switch {
		case i == 0:
			width, size, count = 258, 48, 43
		case i >= courtSize:
			width, size, count = 190, 33, 31
		case i <= 2:
			width, size, count = 214, 40, 37
		}
		a := actor{row: r, Slot: part.slot, Role: role}
		a.NameSize = max(25, min(size, width*10/nameWidth(r.Name)))
		a.CountSize = min(count, 376/len(r.Count))
		f.Cast = append(f.Cast, a)
	}
	return f
}
