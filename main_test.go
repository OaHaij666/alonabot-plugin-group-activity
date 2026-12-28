package main

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AlonaBot/AlonaBot/plugintest"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/permission"
)

func requireText(t *testing.T, result plugintest.Result, parts ...string) plugintest.Sent {
	t.Helper()
	if len(result.Sends) != 1 {
		t.Fatalf("expected one send, got %+v", result)
	}
	sent := result.Sends[0]
	for _, s := range parts {
		if !strings.Contains(sent.Text(), s) {
			t.Fatalf("reply %q does not contain %q", sent.Text(), s)
		}
	}
	return sent
}

func TestGroupActivity(t *testing.T) {
	p := New()
	mod := permission.Platform("plugintest.moderator").Implies(permission.ChatAdmin).LabelKey("moderator")
	now := plugintest.NewClock(time.Date(2024, time.March, 4, 0, 14, 50, 0, time.UTC))
	h := plugintest.New(t).Plugin(p).Adapter(plugintest.AdapterID, mod).WithClock(now).Start()
	admin := plugintest.User{ID: "admin", Name: "Alice", Permissions: []permission.Permission{mod.Permission()}}
	member := plugintest.User{ID: "member", Name: "Bob"}
	other := plugintest.Group("other")
	group := plugintest.Group("test")

	if r := h.Text(group, member, "Hello"); len(r.Sends) != 0 {
		t.Fatal(r)
	}
	h.Text(group, member, "Again")
	h.Text(other, member, "Isolated")
	h.Text(plugintest.Private(member.ID), member, "Private")
	h.Text(group, plugintest.User{ID: plugintest.AccountID, Name: "Bot"}, "Bot echo")
	mention := message.Chain{message.Mention(plugintest.AccountID), message.Text(" 总发言榜 ")}
	h.Message(group, admin, mention)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	sends, err := h.WaitBackgroundSends(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	requireText(t, plugintest.Result{Sends: sends}, "All-time activity", "1. Bob — 2 messages", "2. Alice — 1 messages")
	h.Message(other, member, mention)
	otherSends, err := h.WaitBackgroundSends(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	r := plugintest.Result{Sends: otherSends}
	requireText(t, r, "1. Bob — 2 messages")
	if strings.Contains(r.Sends[0].Text(), "Alice") {
		t.Fatal("leaked another group's ranking")
	}
	for _, text := range []string{"今日发言榜", "/发言榜 今日", "/activity total"} {
		if got := h.Text(other, member, text); len(got.Sends) != 0 || len(h.TakeBackgroundSends()) != 0 {
			t.Fatalf("unexpected response without mention: %s", text)
		}
	}

	denied := h.Text(group, member, "/activity-push daily 09:00 total")
	deniedPermission := false
	for _, d := range denied.Diagnostics {
		if errcode.Of(d.Err) == errcode.PermissionDenied {
			deniedPermission = true
		}
	}
	if !deniedPermission {
		t.Fatalf("member must not configure auto-push: %+v", denied)
	}
	requireText(t, h.Text(group, admin, "/发言推送"), "does not have")
	requireText(t, h.Text(group, admin, "/发言推送 状态"), "does not have")
	sent := requireText(t, h.Text(group, admin, "/发言推送 每天 09:00 总榜"), "09:00", "All-time activity")
	requireText(t, h.Text(group, admin, "/activity-push weekly 08:15 total"), "every Monday", "08:15")
	requireText(t, h.Text(group, admin, "/activity-push status"), "08:15")
	now.Advance(10 * time.Second) // Monday 08:15:00 Asia/Shanghai.
	pushCtx, pushCancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer pushCancel()
	pushes, err := h.WaitBackgroundSends(pushCtx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := requireText(t, plugintest.Result{Sends: pushes}, "All-time activity", "Alice", "Bob"); got.To != sent.To {
		t.Fatalf("scheduled target=%q, expected %q", got.To, sent.To)
	}

	requireText(t, h.Text(group, admin, "/activity-push off"), "leaderboards are off")
	requireText(t, h.Text(group, admin, "/activity-push status"), "does not have")
}

func TestWebPlans(t *testing.T) {
	p := New()
	now := plugintest.NewClock(time.Date(2024, time.March, 4, 0, 14, 50, 0, time.UTC))
	h := plugintest.New(t).Plugin(p).WithClock(now).Admin("owner").Config(p, `{
		"image_enabled":false,"theme":"naiwa","top_n":20,
		"push_plans":[
			{"groups":["test:group:red","test:group:blue","test:group:empty"],"frequency":"weekly","time":"08:15","period":"total","enabled":true},
			{"groups":["test:group:paused"],"time":"08:15","enabled":false},
			{"groups":["test:group:auto"]}
		]}`).Start()
	admin := plugintest.User{ID: "owner", Name: "Admin"}
	red, blue := plugintest.Group("red"), plugintest.Group("blue")
	h.Text(red, plugintest.User{ID: "a", Name: "Alice"}, "hi")
	h.Text(blue, plugintest.User{ID: "b", Name: "Bob"}, "hi")
	requireText(t, h.Text(plugintest.Group("paused"), admin, "/activity-push daily 08:15 total"), "paused", "WebUI")
	requireText(t, h.Text(plugintest.Group("auto"), admin, "/activity-push status"), "09:00", "Yesterday", "WebUI")
	a := requireText(t, h.Text(red, admin, "/activity-push off"), "08:15", "every Monday", "WebUI")
	b := requireText(t, h.Text(blue, admin, "/activity-push status"), "08:15", "WebUI")
	requireText(t, h.Text(plugintest.Group("other"), admin, "/activity-push daily 10:00 total"), "10:00")
	now.Advance(10 * time.Second)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	sends, err := h.WaitBackgroundSends(ctx, 2)
	if err != nil || len(sends) != 2 {
		t.Fatalf("scheduled sends: %+v, %v", sends, err)
	}
	want := map[string]string{a.To: "Alice", b.To: "Bob"}
	for _, sent := range sends {
		if name, ok := want[sent.To]; !ok || !strings.Contains(sent.Text(), name) || !strings.Contains(sent.Text(), "All-time activity") {
			t.Fatalf("wrong destination or ranking: %+v", sent)
		}
		delete(want, sent.To)
	}
}

// Ensure both scope behavior and static-task dispatch work in a real test Core.
func TestCleanupJob(t *testing.T) {
	p := New()
	var ran atomic.Bool
	p.OnReady(func(context.Context) error { ran.Store(true); return nil })
	h := plugintest.New(t).Plugin(p).Start()
	r := h.Trigger(p, "prune-dedup")
	if !ran.Load() || len(r.Sends) != 0 || len(r.Outcomes) != 1 || r.Outcomes[0].Err != nil {
		t.Fatal(r)
	}
}
