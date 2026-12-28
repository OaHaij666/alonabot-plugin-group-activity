package bot

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/AlonaBot/AlonaBot/contracts/configschema"
	"github.com/AlonaBot/AlonaBot/plugintest"
	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/component"
	"github.com/AlonaBot/AlonaBot/sdk/config"
	"github.com/AlonaBot/AlonaBot/sdk/task"
	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
)

func testConfig(t *testing.T, schema []byte, raw string) config.Config {
	t.Helper()
	p := sdk.NewPlugin(component.Metadata{ID: "alonabot-plugin-group-activity", ConfigSchema: schema})
	plugintest.New(t).Plugin(p).Config(p, raw).Start()
	return p.Config()
}

func TestPlanConfig(t *testing.T) {
	schema, err := os.ReadFile("../../plugin_config_schema.json")
	if err != nil {
		t.Fatal(err)
	}
	parsed, problems := configschema.Parse(schema)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	from, ok := parsed.OptionsFrom("push_plans.groups")
	if !ok || from.Source != "core.chats" || from.Filter["chat_type"] != "group" {
		t.Fatal(from)
	}
	load := func(raw string) (map[string]plan, error) {
		// Validate before Start: the harness treats invalid input as fatal.
		var input map[string]any
		if err := json.Unmarshal([]byte(raw), &input); err != nil {
			t.Fatal(err)
		}
		parsed.Complete(input)
		if err := parsed.Validate(input); err != nil {
			return nil, err
		}
		return configuredPlans(testConfig(t, schema, raw))
	}
	if got, err := load(`{"theme":"naiwa","top_n":20}`); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	got, err := load(`{"push_plans":[{"groups":["a:group:1","b:group:1"]},{"groups":["a:group:2"],"frequency":"weekly","time":"8：15"},{"groups":["a:group:3"],"frequency":"monthly","enabled":false}]}`)
	if err != nil || len(got) != 4 {
		t.Fatal(got, err)
	}
	for _, tc := range []struct {
		sid, cron, period string
		enabled           bool
	}{
		{"a:group:1", "0 9 * * *", "yesterday", true},
		{"b:group:1", "0 9 * * *", "yesterday", true},
		{"a:group:2", "15 8 * * 1", "last_week", true},
		{"a:group:3", "0 9 1 * *", "last_month", false},
	} {
		p := got[tc.sid]
		if p.args.SID != tc.sid || !p.args.Managed || p.enabled != tc.enabled || p.cron != tc.cron || p.args.Period != tc.period {
			t.Errorf("unexpected plan: %+v", p)
		}
	}
	for _, row := range []string{
		`{"groups":[]}`, `{"groups":["12345"]}`, `{"groups":["a:private:1"]}`, `{"groups":["a:group:1#thread"]}`,
		`{"groups":["a:group:1"],"time":"24:00"}`, `{"groups":["a:group:1"],"time":"09:00 total"}`,
		`{"groups":["a:group:1"]},{"groups":["a:group:1"],"enabled":false}`,
	} {
		if _, err := load(`{"push_plans":[` + row + `]}`); err == nil {
			t.Errorf("invalid plan accepted: %s", row)
		}
	}
}

func TestReconcilePlans(t *testing.T) {
	makePlan := func(sid string, enabled bool) plan {
		args, cron, _ := parseSchedule("每天 09:00 昨日")
		args.SID, args.Managed = sid, true
		return plan{args, cron, enabled}
	}
	instance := func(p plan, managed bool) task.Instance[pushArgs] {
		p.args.Managed = managed
		return task.Instance[pushArgs]{Args: p.args, Key: scheduleKey(p.args.SID), Cron: p.cron, Timezone: rank.Zone}
	}
	s := &scheduler{byGroup: map[string]plan{}}
	for _, id := range []string{"unchanged", "changed", "paused", "takeover", "new"} {
		s.byGroup[id] = makePlan(id, id != "paused")
	}
	old := instance(s.byGroup["changed"], true)
	old.Args.Period = "total"
	jobs := []task.Instance[pushArgs]{
		instance(s.byGroup["unchanged"], true), old, instance(s.byGroup["paused"], true),
		instance(s.byGroup["takeover"], false), instance(makePlan("deleted", true), true), instance(makePlan("legacy", true), false),
	}
	remove, set := s.changes(jobs)
	if !slices.Equal(remove, []string{scheduleKey("paused"), scheduleKey("deleted")}) || len(set) != 3 {
		t.Fatal(remove, set)
	}
	for _, sid := range []string{"new", "takeover", "changed"} {
		if !slices.Contains(set, s.byGroup[sid]) {
			t.Fatal(sid)
		}
	}
	for _, job := range jobs {
		want := job.Args.SID == "legacy" || job.Args.SID == "unchanged"
		if s.accepts(job.Args) != want {
			t.Errorf("wrong delivery decision: %+v", job)
		}
	}
	current := []task.Instance[pushArgs]{jobs[0], jobs[5]}
	for _, p := range set {
		current = append(current, instance(p, true))
	}
	if r, w := s.changes(current); len(r)+len(w) != 0 {
		t.Fatal("unchanged schedules should survive restart", r, w)
	}
}
