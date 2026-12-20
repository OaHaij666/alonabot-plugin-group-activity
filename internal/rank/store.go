package rank

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/sqlitedb"
)

const duplicateRetention = 7 * 24 * time.Hour

func Migrate(p *sdk.Plugin) {
	sqlitedb.Migrations(p, []sqlitedb.Migration{{ID: 1, Up: createTables}, {ID: 2, Up: createAdapters}})
}

// Core's chat selector supplies a session ID but not the adapter type. Use
// only the platform observed on an actual message to enable QQ portraits.
func createAdapters(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TABLE activity_adapter (
		sid TEXT PRIMARY KEY, adapter TEXT NOT NULL
	) WITHOUT ROWID`)
	return err
}

func (s Store) Adapter(ctx context.Context, sid string) (string, error) {
	var adapter string
	err := s.db.QueryRowContext(ctx, `SELECT adapter FROM activity_adapter WHERE sid = ?`, sid).Scan(&adapter)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return adapter, err
}

func createTables(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
	CREATE TABLE activity_day (
		sid TEXT NOT NULL, day INTEGER NOT NULL, member TEXT NOT NULL, count INTEGER NOT NULL,
		PRIMARY KEY (sid, day, member)
	) WITHOUT ROWID;
	CREATE TABLE activity_member (
		sid TEXT NOT NULL, member TEXT NOT NULL, name TEXT NOT NULL, last_at INTEGER NOT NULL,
		PRIMARY KEY (sid, member)
	) WITHOUT ROWID;
	CREATE TABLE activity_seen (
		sid TEXT NOT NULL, digest BLOB NOT NULL, received INTEGER NOT NULL,
		PRIMARY KEY (sid, digest)
	) WITHOUT ROWID;
	CREATE INDEX activity_seen_received ON activity_seen(received);`)
	return err
}

type Entry struct {
	Member string
	Name   string
	Count  int64
	Rank   int
}

type Store struct{ db *sql.DB }

func Open(ctx context.Context) (Store, error) {
	db, err := sqlitedb.Open(ctx)
	return Store{db}, err
}

// Record atomically deduplicates and counts one group message. No message body is stored.
func (s Store) Record(ctx context.Context, sid, adapter, member, name, id string, happened, received time.Time) error {
	if sid == "" || member == "" || id == "" {
		return errors.New("group message identity is incomplete")
	}
	if happened.IsZero() || happened.After(received) {
		happened = received
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	digest := sha256.Sum256([]byte(id))
	res, err := tx.ExecContext(ctx, `INSERT INTO activity_seen(sid, digest, received) VALUES(?, ?, ?)
		ON CONFLICT(sid, digest) DO NOTHING`, sid, digest[:], received.Unix())
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO activity_day(sid, day, member, count) VALUES(?, ?, ?, 1)
		ON CONFLICT(sid, day, member) DO UPDATE SET count = count + 1`, sid, dayKey(happened), member); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO activity_adapter(sid, adapter) VALUES(?, ?)
		ON CONFLICT(sid) DO UPDATE SET adapter = excluded.adapter WHERE adapter != excluded.adapter`, sid, adapter); err != nil {
		return err
	}
	if name = cleanName(name); name != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO activity_member(sid, member, name, last_at) VALUES(?, ?, ?, ?)
			ON CONFLICT(sid, member) DO UPDATE SET name = excluded.name, last_at = excluded.last_at
			WHERE excluded.last_at >= activity_member.last_at`, sid, member, name, happened.UnixMilli()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return ' '
		}
		return r
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > 24 {
		return string(r[:24]) + "…"
	}
	return string(r)
}

func (s Store) Top(ctx context.Context, sid string, window Window, limit int) ([]Entry, error) {
	args := []any{sid}
	where := "sid = ?"
	if !window.Start.IsZero() {
		where += " AND day >= ? AND day < ?"
		args = append(args, dayKey(window.Start), dayKey(window.End))
	}
	args = append(args, sid, limit)
	rows, err := s.db.QueryContext(ctx, `WITH totals AS (
		SELECT member, SUM(count) AS n FROM activity_day WHERE `+where+` GROUP BY member
	)
	SELECT t.member, COALESCE(m.name, ''), t.n
	FROM totals t LEFT JOIN activity_member m ON m.sid = ? AND m.member = t.member
	ORDER BY t.n DESC, t.member ASC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []Entry
	for rows.Next() {
		var entry Entry
		if err := rows.Scan(&entry.Member, &entry.Name, &entry.Count); err != nil {
			return nil, err
		}
		entry.Rank = len(entries) + 1
		if len(entries) > 0 && entry.Count == entries[len(entries)-1].Count {
			entry.Rank = entries[len(entries)-1].Rank
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s Store) Prune(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM activity_seen WHERE received < ?`, now.Add(-duplicateRetention).Unix())
	return err
}
