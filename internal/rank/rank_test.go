package rank

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/sqlitedb"
)

func TestCalendarWindows(t *testing.T) {
	// Jan 1 is Monday in 2024. In China this instant is already Jan 1.
	now := time.Date(2023, 12, 31, 16, 0, 0, 0, time.UTC)
	for p, want := range map[Period][2]string{
		Today: {"2024-01-01", "2024-01-02"}, Yesterday: {"2023-12-31", "2024-01-01"},
		ThisWeek: {"2024-01-01", "2024-01-08"}, LastWeek: {"2023-12-25", "2024-01-01"},
		ThisMonth: {"2024-01-01", "2024-02-01"}, LastMonth: {"2023-12-01", "2024-01-01"},
	} {
		w := p.Window(now)
		if got := [2]string{w.Start.Format(time.DateOnly), w.End.Format(time.DateOnly)}; got != want {
			t.Errorf("%s: %v, want %v", p, got, want)
		}
	}
	if w := Total.Window(now); !w.Start.IsZero() || !w.End.IsZero() {
		t.Fatal(w)
	}
	w := LastMonth.Window(time.Date(2024, 3, 1, 0, 0, 0, 0, location))
	if len := w.End.Sub(w.Start); len != 29*24*time.Hour {
		t.Fatal(w)
	}
}

func TestStore(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "activity.sqlite")
	open := func() Store {
		db, err := sqlitedb.OpenFile(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return Store{db}
	}
	s := open()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := createTables(ctx, tx); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := createAdapters(ctx, tx); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2024, 3, 4, 12, 0, 0, 0, location) // Monday
	sid := "qq:group:example"
	add := func(sid, member, name, id string, ago int) {
		t.Helper()
		if err := s.Record(ctx, sid, "onebot11", member, name, id, now.AddDate(0, 0, -ago), now); err != nil {
			t.Fatal(err)
		}
	}
	add(sid, "a", "Ali\nce\u202e", "1", 0)
	add(sid, "a", "not applied for a duplicate", "1", 0)
	add(sid, "b", "Bob", "2", 0)
	add(sid, "a", "old name", "3", 1)
	add(sid, "b", "Bob", "4", 7)
	add(sid, "b", "Bob", "5", 14)
	add("qq:group:other", "a", "Another Alice", "1", 0) // Same message ID, different group.
	add("qq2:group:example", "a", "Other bot", "1", 0)
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	s = open() // Verify persistence across opening a new connection.
	for id, want := range map[string]string{sid: "onebot11", "unknown:group:example": ""} {
		if got, err := s.Adapter(ctx, id); err != nil || got != want {
			t.Fatalf("stored adapter = %q, %v; want %q", got, err, want)
		}
	}
	for p, want := range map[Period][]Entry{
		Today: {{"a", "Ali ce", 1, 1}, {"b", "Bob", 1, 1}}, Yesterday: {{"a", "Ali ce", 1, 1}},
		ThisWeek: {{"a", "Ali ce", 1, 1}, {"b", "Bob", 1, 1}}, LastWeek: {{"a", "Ali ce", 1, 1}, {"b", "Bob", 1, 1}},
		ThisMonth: {{"a", "Ali ce", 2, 1}, {"b", "Bob", 1, 2}}, LastMonth: {{"b", "Bob", 2, 1}},
		Total: {{"b", "Bob", 3, 1}, {"a", "Ali ce", 2, 2}},
	} {
		got, err := s.Top(ctx, sid, p.Window(now), 10)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %+v, %v; want %+v", p, got, err, want)
		}
	}
	for _, other := range []string{"qq:group:other", "qq2:group:example"} {
		top, err := s.Top(ctx, other, Total.Window(now), 1)
		if err != nil || len(top) != 1 || top[0].Count != 1 {
			t.Fatalf("%s: %+v, %v", other, top, err)
		}
	}
	if err := s.Prune(ctx, now.Add(duplicateRetention+time.Second)); err != nil {
		t.Fatal(err)
	}
	var seen int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM activity_seen").Scan(&seen); err != nil || seen != 0 {
		t.Fatalf("seen=%d (%v)", seen, err)
	}
	top, err := s.Top(ctx, sid, Total.Window(now), 1)
	if err != nil || !slices.Equal(top, []Entry{{"b", "Bob", 3, 1}}) {
		t.Fatalf("prune changed totals: %+v, %v", top, err)
	}

	// Concurrent deliveries get one transaction apiece and only one may count this ID.
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if err := s.Record(context.Background(), sid, "onebot11", "a", "Ali ce", "concurrent", now, now); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	top, err = s.Top(ctx, sid, Total.Window(now), 10)
	if err != nil || !slices.Equal(top, []Entry{{"a", "Ali ce", 3, 1}, {"b", "Bob", 3, 1}}) {
		t.Fatalf("concurrent totals = %+v, %v", top, err)
	}
}
