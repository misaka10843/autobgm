package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS subscriptions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL,
	year TEXT NOT NULL DEFAULT '',
	season INTEGER NOT NULL DEFAULT 1,
	bangumi_id INTEGER NOT NULL DEFAULT 0,
	mikan_id TEXT NOT NULL DEFAULT '',
	rss_url TEXT NOT NULL,
	subgroup TEXT NOT NULL DEFAULT '',
	filter_regex TEXT NOT NULL DEFAULT '',
	exclude_regex TEXT NOT NULL DEFAULT '',
	rename_regex TEXT NOT NULL DEFAULT '',
	episode_offset INTEGER NOT NULL DEFAULT 0,
	season_offset INTEGER NOT NULL DEFAULT 0,
	start_episode INTEGER NOT NULL DEFAULT 0,
	total_episodes INTEGER NOT NULL DEFAULT 0,
	skip_existing INTEGER NOT NULL DEFAULT 1,
	air_weekday INTEGER NOT NULL DEFAULT -1,
	episode_type TEXT NOT NULL DEFAULT 'episode',
	poster_url TEXT NOT NULL DEFAULT '',
	enabled INTEGER NOT NULL DEFAULT 1,
	last_item_at DATETIME,
	stale_notified_at DATETIME,
	deleted_at DATETIME,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS torrents (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	guid TEXT NOT NULL UNIQUE,
	subscription_id INTEGER NOT NULL,
	title TEXT NOT NULL,
	torrent_url TEXT NOT NULL,
	qb_hash TEXT NOT NULL DEFAULT '',
	episode_key TEXT NOT NULL DEFAULT '',
	revision INTEGER NOT NULL DEFAULT 1,
	status TEXT NOT NULL DEFAULT 'pending',
	error_msg TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	FOREIGN KEY(subscription_id) REFERENCES subscriptions(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_torrents_qb_hash ON torrents(qb_hash);
CREATE INDEX IF NOT EXISTS idx_torrents_sub_id ON torrents(subscription_id);

CREATE TABLE IF NOT EXISTS activity_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	action TEXT NOT NULL,
	anime_title TEXT NOT NULL DEFAULT '',
	detail TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_activity_logs_created ON activity_logs(created_at DESC);

CREATE TABLE IF NOT EXISTS notifications (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	level TEXT NOT NULL DEFAULT 'info',
	category TEXT NOT NULL DEFAULT 'system',
	title TEXT NOT NULL,
	message TEXT NOT NULL DEFAULT '',
	subscription_id INTEGER NOT NULL DEFAULT 0,
	read INTEGER NOT NULL DEFAULT 0,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_notifications_read_created ON notifications(read, created_at DESC);
`

type DB struct {
	sql *sql.DB
}

func Open(ctx context.Context, path string) (*DB, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)", path)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	conn.SetMaxOpenConns(1)
	if _, err := conn.ExecContext(ctx, schemaSQL); err != nil {
		conn.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}
	if err := migrateColumns(ctx, conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("migrate columns: %w", err)
	}
	return &DB{sql: conn}, nil
}

func migrateColumns(ctx context.Context, conn *sql.DB) error {
	tableMigrations := map[string][]struct {
		col string
		ddl string
	}{
		"subscriptions": {
			{"start_episode", `ALTER TABLE subscriptions ADD COLUMN start_episode INTEGER NOT NULL DEFAULT 0`},
			{"total_episodes", `ALTER TABLE subscriptions ADD COLUMN total_episodes INTEGER NOT NULL DEFAULT 0`},
			{"skip_existing", `ALTER TABLE subscriptions ADD COLUMN skip_existing INTEGER NOT NULL DEFAULT 1`},
			{"air_weekday", `ALTER TABLE subscriptions ADD COLUMN air_weekday INTEGER NOT NULL DEFAULT -1`},
			{"last_item_at", `ALTER TABLE subscriptions ADD COLUMN last_item_at DATETIME`},
			{"stale_notified_at", `ALTER TABLE subscriptions ADD COLUMN stale_notified_at DATETIME`},
			{"deleted_at", `ALTER TABLE subscriptions ADD COLUMN deleted_at DATETIME`},
		},
		"torrents": {
			{"episode_key", `ALTER TABLE torrents ADD COLUMN episode_key TEXT NOT NULL DEFAULT ''`},
			{"revision", `ALTER TABLE torrents ADD COLUMN revision INTEGER NOT NULL DEFAULT 1`},
		},
	}

	for table, migrations := range tableMigrations {
		rows, err := conn.QueryContext(ctx, fmt.Sprintf(`PRAGMA table_info(%s)`, table))
		if err != nil {
			return err
		}
		existing := make(map[string]bool)
		for rows.Next() {
			var cid int
			var name, ctype string
			var notNull int
			var dflt sql.NullString
			var pk int
			if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
				rows.Close()
				return err
			}
			existing[name] = true
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, m := range migrations {
			if existing[m.col] {
				continue
			}
			if _, err := conn.ExecContext(ctx, m.ddl); err != nil {
				return fmt.Errorf("add column %s.%s: %w", table, m.col, err)
			}
		}
	}
	return nil
}

func (d *DB) Close() error {
	return d.sql.Close()
}
