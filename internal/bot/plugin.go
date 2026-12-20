// Package bot connects the message ledger to AlonaBot routes and tasks.
package bot

import (
	"context"
	"strings"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/event"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/permission"
	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
)

func Register(p *sdk.Plugin) {
	rank.Migrate(p)
	// Capture before command or agent dispatch so commands count like other messages.
	p.PreEvent(event.MessageCreated).ID("activity.capture").Priority(-100).Handle(capture)
	// Configuration changes use Core's restart mode. Validate before activation;
	// only the active generation is allowed to change persistent tasks.
	plans := &scheduler{}
	p.OnStart(func(context.Context) error {
		items, err := configuredPlans(p.Config())
		if err == nil {
			plans.byGroup = items
		}
		return err
	})
	p.OnActivated(plans.activate)
	p.Command("发言推送").Alias("activity-push").Args("settings").Optional("settings").RawTail().
		Permission(permission.ChatAdmin.Or(permission.Admin)).Description("Manage scheduled rankings in this group").
		UsageKey("push.usage").Handle(plans.command)
	p.OnTask(pushTask).Handle(plans.send)
	p.Cron("prune-dedup", "17 4 * * *").Timezone(rank.Zone).Handle(prune)
}

func groupMember(e *message.Event) bool {
	return e != nil && e.ChatType == message.ChatGroup && e.Session != "" && e.Actor != nil &&
		e.Actor.ExternalUserID != "" && e.Actor.ExternalUserID != e.AccountID
}

func capture(c *sdk.PreEventContext, p *message.CreatedPayload) (*message.CreatedPayload, error) {
	e := c.Event()
	if !groupMember(e) || p.PlatformMessageID == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(c, time.Second)
	defer cancel()
	s, err := rank.Open(ctx)
	if err == nil {
		err = s.Record(ctx, e.Session, e.AdapterID, e.Actor.ExternalUserID, e.Actor.DisplayName, p.PlatformMessageID, e.OccurredAt, time.Now())
	}
	if err != nil {
		// The ranking plugin must not block unrelated commands or replies.
		c.Logger().Warn("Group activity: could not record a message", "error", err)
	}
	// Handle exact requests addressed to this bot before Agent dispatch.
	if period, ok := queryPeriod(p.Chain, e.AccountID); ok {
		c.StopPropagation()
		if err := replyRank(c, e.Session, period); err != nil {
			c.Logger().Warn("Group activity: could not reply to the ranking query", "error", err)
		}
	}
	return nil, nil
}

func queryPeriod(chain message.Chain, account string) (rank.Period, bool) {
	var text strings.Builder
	addressed := false
	for _, seg := range chain {
		switch seg := seg.(type) {
		case message.MentionSegment:
			if account == "" || seg.ExternalUserID != account {
				return "", false
			}
			addressed = true
		case message.TextSegment:
			text.WriteString(seg.Text)
		default:
			return "", false
		}
	}
	if !addressed {
		return "", false
	}
	query := strings.TrimSpace(text.String())
	if strings.HasSuffix(query, "发言榜") {
		return rank.ParsePeriod(query)
	}
	// English requests must also include a ranking keyword.
	if period, ok := strings.CutPrefix(strings.ToLower(query), "activity "); ok {
		return rank.ParsePeriod(period)
	}
	return "", false
}

func prune(c *sdk.TaskContext) error {
	s, err := rank.Open(c)
	if err != nil {
		return err
	}
	return s.Prune(c, time.Now())
}
