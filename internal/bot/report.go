package bot

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/config"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/media"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/render"
	"github.com/AlonaBot/AlonaBot/sdk/send"
	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/card"
	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
)

type report struct {
	Period  rank.Period
	Window  rank.Window
	Entries []rank.Entry
}

type translator interface{ T(string, ...any) string }

// loadReport is shared by queries and pushes and contains no presentation logic.
func loadReport(ctx context.Context, sid string, period rank.Period, at time.Time, limit int64) (report, error) {
	window := period.Window(at)
	s, err := rank.Open(ctx)
	if err != nil {
		return report{}, err
	}
	entries, err := s.Top(ctx, sid, window, int(min(20, max(1, limit))))
	return report{period, window, entries}, err
}

func periodLabel(c translator, period rank.Period) string {
	return c.T("rank.period." + string(period))
}

func textReport(c translator, r report) string {
	const date = "2006-01-02"
	var b strings.Builder
	b.WriteString(periodLabel(c, r.Period))
	if !r.Window.Start.IsZero() {
		start, end := r.Window.Start.Format(date), r.Window.End.AddDate(0, 0, -1).Format(date)
		b.WriteString(" · " + start)
		if start != end {
			b.WriteString(" ~ " + end)
		}
	}
	if len(r.Entries) == 0 {
		b.WriteString("\n" + c.T("rank.empty"))
	}
	for _, e := range r.Entries {
		name := e.Name
		if name == "" {
			name = c.T("rank.member")
		}
		b.WriteString("\n" + c.T("rank.row", "rank", e.Rank, "name", name, "count", e.Count))
	}
	return b.String()
}

type reportContext interface {
	context.Context
	translator
	Config() config.Values
	Logger() *slog.Logger
}

// Resolve once per image, not when a schedule is created. Core validates
// the option IDs; repeated IDs in imported settings must not add weight.
func reportTheme(cfg config.Values, draw func(int) int) string {
	if theme := cfg.String("theme"); theme != "random" {
		return theme
	}
	pool := cfg.Strings("random_themes")
	if len(pool) == 0 {
		pool = []string{"p5", "miku", "naiwa", "shan", "bubble", "pig", "whale", "tushan", "minimal", "trial"}
	} else {
		slices.Sort(pool)
		pool = slices.Compact(pool)
	}
	return pool[draw(len(pool))]
}

// An empty engine delegates to htmlrender. This also preserves compatibility
// with installations that serve only Chromium or only Blitz.
func reportEngine(cfg config.Values) render.EngineName {
	switch cfg.String("render_engine") {
	case "blitz":
		return render.Blitz
	case "chromium":
		return render.Chromium
	default:
		return ""
	}
}

// Render before sending. Never send a second message after an uncertain delivery.
func reportSegment(c reportContext, r report, adapter string) message.Segment {
	if len(r.Entries) == 0 || !c.Config().Bool("image_enabled") {
		return message.Text(textReport(c, r))
	}
	ctx, cancel := context.WithTimeout(c, 8*time.Second)
	defer cancel()
	var avatars card.Avatars
	if adapter == "onebot11" && c.Config().Bool("qq_avatars") {
		avatars = card.LoadQQAvatars(ctx, r.Entries)
	}
	theme := reportTheme(c.Config(), rand.IntN)
	req := card.Request(theme, periodLabel(c, r.Period), c.T("rank.member"), r.Window, r.Entries, avatars)
	req.Engine = reportEngine(c.Config())
	image, err := render.Image(ctx, req)
	if err == nil {
		var segment message.ImageSegment
		segment, err = media.Image(ctx, image.ImageBytes)
		if err == nil {
			return segment
		}
	}
	c.Logger().Warn("Group activity: image unavailable, using text", "code", errcode.Of(err))
	return message.Text(textReport(c, r))
}

type rankingReply interface {
	reportContext
	Event() *message.Event
	Reply(string, ...message.Segment) error
	Send(message.Content, ...send.Options) (*message.SendResult, error)
}

func replyRank(c rankingReply, sid string, period rank.Period) error {
	r, err := loadReport(c, sid, period, time.Now(), c.Config().Int("top_n"))
	if err != nil {
		return c.Reply(c.T("rank.failed"))
	}
	_, err = c.Send(reportSegment(c, r, c.Event().AdapterID), send.Options{ReplyConfig: true})
	return err
}
