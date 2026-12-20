package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/config"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/task"
	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
)

type plan struct {
	args    pushArgs
	cron    string
	enabled bool
}

// byGroup is immutable for this activation. Only changes to the persisted
// tasks need serialization; rendering or delivering a report never takes mu.
type scheduler struct {
	mu      sync.Mutex
	byGroup map[string]plan
}

func configuredPlans(values config.Values) (map[string]plan, error) {
	out := make(map[string]plan)
	for i, item := range values.Objects("push_plans") {
		freq, period := item.String("frequency"), item.String("period")
		at := strings.TrimSpace(strings.ReplaceAll(item.String("time"), "：", ":"))
		if _, err := time.Parse("15:04", at); err != nil {
			return nil, fmt.Errorf("定时推送第 %d 行：请填写有效的 24 小时时间，例如 09:00", i+1)
		}
		if period == "auto" {
			period = ""
		} else if !rank.Period(period).Valid() {
			return nil, fmt.Errorf("定时推送第 %d 行：请选择榜单", i+1)
		}
		args, cron, ok := parseSchedule(freq + " " + at + " " + period)
		if !ok || args.Frequency != freq {
			return nil, fmt.Errorf("定时推送第 %d 行：请选择发送频率", i+1)
		}
		args.Managed = true
		groups := item.Strings("groups")
		if len(groups) == 0 {
			return nil, fmt.Errorf("定时推送第 %d 行：请至少选择一个群", i+1)
		}
		for _, sid := range groups {
			_, chat, _, thread, err := message.ParseSID(sid)
			if err != nil || chat != message.ChatGroup || thread != "" {
				return nil, fmt.Errorf("定时推送第 %d 行：请重新选择群聊", i+1)
			}
			if _, exists := out[sid]; exists {
				return nil, fmt.Errorf("定时推送第 %d 行：群聊重复，每个群只能选择一次", i+1)
			}
			args.SID = sid
			out[sid] = plan{args, cron, item.Bool("enabled")}
		}
	}
	return out, nil
}

func (s *scheduler) activate(ctx context.Context) {
	for _, delay := range []time.Duration{0, time.Second, 5 * time.Second, 30 * time.Second} {
		if delay > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
		if err := s.reconcile(ctx); err == nil || ctx.Err() != nil {
			return
		} else {
			slog.WarnContext(ctx, "Group activity: cannot sync scheduled leaderboards", "error", err)
		}
	}
}

func (s *scheduler) reconcile(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	jobs, err := pushTask.List(ctx)
	if err != nil {
		return err
	}
	remove, set := s.changes(jobs)
	var errs []error
	for _, key := range remove {
		if err := pushTask.Cancel(ctx, key); err != nil && errcode.Of(err) != errcode.NotFound {
			errs = append(errs, err)
		}
	}
	for _, p := range set {
		if _, err := pushTask.Cron(ctx, p.cron, p.args, task.Key(scheduleKey(p.args.SID)), task.Timezone(rank.Zone)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Keep unselected command jobs from previous versions. Replace by stable key
// rather than canceling first, and never reset a matching job's next run.
func (s *scheduler) changes(jobs []task.Instance[pushArgs]) (remove []string, set []plan) {
	current := make(map[string]task.Instance[pushArgs], len(jobs))
	for _, job := range jobs {
		p, selected := s.byGroup[job.Args.SID]
		if (selected && !p.enabled) || (!selected && job.Args.Managed) {
			remove = append(remove, job.Key)
		}
		current[job.Key] = job
	}
	for _, p := range s.byGroup {
		job := current[scheduleKey(p.args.SID)]
		if p.enabled && (job.Args != p.args || job.Cron != p.cron || job.Timezone != rank.Zone) {
			set = append(set, p)
		}
	}
	return remove, set
}

// A task dispatched while the new generation activates may still have the old payload.
func (s *scheduler) accepts(args pushArgs) bool {
	if p, selected := s.byGroup[args.SID]; selected {
		return p.enabled && args == p.args
	}
	return !args.Managed
}
