package bot

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/task"
	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
)

var pushTask = task.New[pushArgs]("activity-ranking")

// The Core persists both the trigger and this payload; no separate schedule state is needed.
type pushArgs struct {
	SID       string `json:"sid"`
	Adapter   string `json:"adapter,omitempty"`
	Period    string `json:"period"`
	Frequency string `json:"frequency"`
	Time      string `json:"time"`
	Managed   bool   `json:"managed,omitempty"` // Set only by the WebUI configuration.
}

func scheduleKey(sid string) string {
	key := sha256.Sum256([]byte(sid))
	return hex.EncodeToString(key[:])
}

type pushCommand struct {
	Settings *string `arg:"settings,raw"`
}

func (s *scheduler) command(c *sdk.CommandContext, argsIn pushCommand) error {
	e := c.Event()
	if !groupMember(e) {
		return c.Reply(c.T("rank.group_only"))
	}
	sid := e.Session
	var text string
	if argsIn.Settings != nil {
		text = strings.TrimSpace(*argsIn.Settings)
	}
	if p, managed := s.byGroup[sid]; managed {
		if !p.enabled {
			return c.Reply(c.T("push.paused") + "\n" + c.T("push.managed"))
		}
		jobs, err := pushTask.List(c)
		if err != nil {
			return c.Reply(c.T("push.failed"))
		}
		for _, job := range jobs {
			if job.Key == scheduleKey(sid) && job.Args == p.args && job.Cron == p.cron && job.Timezone == rank.Zone {
				return c.Reply(scheduleSummary(c, p.args) + "\n" + c.T("push.managed"))
			}
		}
		return c.Reply(c.T("push.pending") + "\n" + c.T("push.managed"))
	}
	switch strings.ToLower(text) {
	case "关闭", "取消", "off":
		s.mu.Lock()
		err := pushTask.Cancel(c, scheduleKey(sid))
		s.mu.Unlock()
		if err != nil && errcode.Of(err) != errcode.NotFound {
			return c.Reply(c.T("push.failed"))
		}
		return c.Reply(c.T("push.off"))
	case "", "状态", "status":
		jobs, err := pushTask.List(c)
		if err != nil {
			return c.Reply(c.T("push.failed"))
		}
		for _, job := range jobs {
			if job.Key == scheduleKey(sid) && job.Args.SID == sid && !job.Args.Managed {
				return c.Reply(scheduleSummary(c, job.Args))
			}
		}
		return c.Reply(c.T("push.not_set") + "\n" + c.T("push.usage"))
	}
	args, cron, ok := parseSchedule(text)
	if !ok {
		return c.Reply(c.T("push.usage"))
	}
	args.SID, args.Adapter = sid, e.AdapterID
	s.mu.Lock()
	_, err := pushTask.Cron(c, cron, args, task.Key(scheduleKey(sid)), task.Timezone(rank.Zone))
	s.mu.Unlock()
	if err != nil {
		slog.WarnContext(c, "Group activity: could not set schedule", "code", errcode.Of(err))
		return c.Reply(c.T("push.failed"))
	}
	return c.Reply(scheduleSummary(c, args))
}

func parseSchedule(text string) (pushArgs, string, bool) {
	args := pushArgs{Frequency: "daily", Period: string(rank.Yesterday)}
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return pushArgs{}, "", false
	}
	pattern := "* * *"
	switch strings.ToLower(fields[0]) {
	case "每天", "daily":
		fields = fields[1:]
	case "每周", "每周一", "weekly":
		fields = fields[1:]
		pattern, args.Frequency, args.Period = "* * 1", "weekly", string(rank.LastWeek)
	case "每月", "每月1日", "monthly":
		fields = fields[1:]
		pattern, args.Frequency, args.Period = "1 * *", "monthly", string(rank.LastMonth)
	}
	if len(fields) == 0 {
		return pushArgs{}, "", false
	}
	at, err := time.Parse("15:04", fields[0])
	if err != nil {
		return pushArgs{}, "", false
	}
	if len(fields) > 1 {
		period, ok := rank.ParsePeriod(strings.Join(fields[1:], " "))
		if !ok {
			return pushArgs{}, "", false
		}
		args.Period = string(period)
	}
	args.Time = at.Format("15:04")
	return args, fmt.Sprintf("%d %d %s", at.Minute(), at.Hour(), pattern), true
}

func scheduleSummary(c translator, args pushArgs) string {
	return c.T("push.summary", "frequency", c.T("push."+args.Frequency), "time", args.Time,
		"period", periodLabel(c, rank.Period(args.Period)), "zone", rank.Zone)
}

func (s *scheduler) send(c *sdk.TaskContext, args pushArgs) error {
	period := rank.Period(args.Period)
	_, chat, _, _, err := message.ParseSID(args.SID)
	p, ok := c.Event().Payload.(*message.ScheduledPayload)
	if err != nil || chat != message.ChatGroup || !period.Valid() || !ok || p.TaskKey != scheduleKey(args.SID) || p.ScheduledAt.IsZero() {
		return errors.New("invalid group activity schedule")
	}
	if !s.accepts(args) {
		return nil
	}
	r, err := loadReport(c, args.SID, period, p.ScheduledAt, c.Config().Int("top_n"))
	if err != nil || len(r.Entries) == 0 {
		return err
	}
	if args.Adapter == "" && c.Config().Bool("image_enabled") && c.Config().Bool("qq_avatars") {
		if store, err := rank.Open(c); err == nil {
			args.Adapter, err = store.Adapter(c, args.SID)
			if err != nil {
				slog.WarnContext(c, "Group activity: cannot load adapter, using local avatars", "error", err)
			}
		}
	}
	receipt, err := c.SendTo(args.SID, reportSegment(c, r, args.Adapter))
	if err != nil {
		return err
	}
	if receipt == nil || receipt.Status != message.SendAccepted {
		// Do not retry: an uncertain send may have reached the chat.
		return errors.New("could not confirm group activity delivery")
	}
	return nil
}
