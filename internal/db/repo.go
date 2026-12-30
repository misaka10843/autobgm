package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/misaka10843/autobgm/internal/model"
)

var ErrNotFound = errors.New("record not found")

func (d *DB) CreateSubscription(ctx context.Context, sub *model.Subscription) error {
	now := time.Now().UTC()
	if sub.Season == 0 && sub.EpisodeType != model.EpisodeTypeMovie {
		sub.Season = 1
	}
	if sub.EpisodeType == "" {
		sub.EpisodeType = model.EpisodeTypeSeries
	}
	res, err := d.sql.ExecContext(ctx, `
		INSERT INTO subscriptions (
			title, year, season, bangumi_id, mikan_id, rss_url, subgroup,
			filter_regex, exclude_regex, rename_regex, episode_offset, season_offset,
			start_episode, total_episodes, skip_existing, air_weekday,
			episode_type, poster_url, enabled, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sub.Title, sub.Year, sub.Season, sub.BangumiID, sub.MikanID, sub.RSSURL, sub.Subgroup,
		sub.FilterRegex, sub.ExcludeRegex, sub.RenameRegex, sub.EpisodeOffset, sub.SeasonOffset,
		sub.StartEpisode, sub.TotalEpisodes, boolToInt(sub.SkipExisting), sub.AirWeekday,
		string(sub.EpisodeType), sub.PosterURL, boolToInt(sub.Enabled), now, now,
	)
	if err != nil {
		return fmt.Errorf("insert subscription: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("subscription last insert id: %w", err)
	}
	sub.ID = id
	sub.CreatedAt = now
	sub.UpdatedAt = now
	return nil
}

func (d *DB) UpdateSubscription(ctx context.Context, sub *model.Subscription) error {
	now := time.Now().UTC()
	res, err := d.sql.ExecContext(ctx, `
		UPDATE subscriptions SET
			title=?, year=?, season=?, bangumi_id=?, mikan_id=?, rss_url=?, subgroup=?,
			filter_regex=?, exclude_regex=?, rename_regex=?, episode_offset=?, season_offset=?,
			start_episode=?, total_episodes=?, skip_existing=?, air_weekday=?,
			episode_type=?, poster_url=?, enabled=?, updated_at=?
		WHERE id=?`,
		sub.Title, sub.Year, sub.Season, sub.BangumiID, sub.MikanID, sub.RSSURL, sub.Subgroup,
		sub.FilterRegex, sub.ExcludeRegex, sub.RenameRegex, sub.EpisodeOffset, sub.SeasonOffset,
		sub.StartEpisode, sub.TotalEpisodes, boolToInt(sub.SkipExisting), sub.AirWeekday,
		string(sub.EpisodeType), sub.PosterURL, boolToInt(sub.Enabled), now, sub.ID,
	)
	if err != nil {
		return fmt.Errorf("update subscription %d: %w", sub.ID, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update subscription rows affected: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	sub.UpdatedAt = now
	return nil
}

func (d *DB) DeleteSubscription(ctx context.Context, id int64) error {
	now := time.Now().UTC()
	res, err := d.sql.ExecContext(ctx, `
		UPDATE subscriptions SET enabled=0, deleted_at=?, updated_at=?
		WHERE id=? AND deleted_at IS NULL`, now, now, id)
	if err != nil {
		return fmt.Errorf("soft delete subscription %d: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("soft delete subscription rows affected: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) RestoreSubscription(ctx context.Context, id int64) error {
	now := time.Now().UTC()
	res, err := d.sql.ExecContext(ctx, `
		UPDATE subscriptions SET deleted_at=NULL, enabled=1, updated_at=?
		WHERE id=? AND deleted_at IS NOT NULL`, now, id)
	if err != nil {
		return fmt.Errorf("restore subscription %d: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("restore subscription rows affected: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) PurgeSubscription(ctx context.Context, id int64) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin purge tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var title string
	if err := tx.QueryRowContext(ctx, `SELECT title FROM subscriptions WHERE id=?`, id).Scan(&title); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("lookup subscription %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM notifications WHERE subscription_id=?`, id); err != nil {
		return fmt.Errorf("delete notifications for %d: %w", id, err)
	}
	if title != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM activity_logs WHERE anime_title=?`, title); err != nil {
			return fmt.Errorf("delete activity logs for %d: %w", id, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM torrents WHERE subscription_id=?`, id); err != nil {
		return fmt.Errorf("delete torrents for %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM subscriptions WHERE id=?`, id); err != nil {
		return fmt.Errorf("delete subscription %d: %w", id, err)
	}
	return tx.Commit()
}

func (d *DB) EmptySubscriptionTrash(ctx context.Context) (int64, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin empty trash tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `SELECT id, title FROM subscriptions WHERE deleted_at IS NOT NULL`)
	if err != nil {
		return 0, fmt.Errorf("list trashed subscriptions: %w", err)
	}
	type target struct {
		id    int64
		title string
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.id, &t.title); err != nil {
			rows.Close()
			return 0, err
		}
		targets = append(targets, t)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, t := range targets {
		if _, err := tx.ExecContext(ctx, `DELETE FROM notifications WHERE subscription_id=?`, t.id); err != nil {
			return 0, err
		}
		if t.title != "" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM activity_logs WHERE anime_title=?`, t.title); err != nil {
				return 0, err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM torrents WHERE subscription_id=?`, t.id); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM subscriptions WHERE id=?`, t.id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int64(len(targets)), nil
}

func (d *DB) GetSubscription(ctx context.Context, id int64) (*model.Subscription, error) {
	row := d.sql.QueryRowContext(ctx, `
		SELECT id, title, year, season, bangumi_id, mikan_id, rss_url, subgroup,
			filter_regex, exclude_regex, rename_regex, episode_offset, season_offset,
			start_episode, total_episodes, skip_existing, air_weekday,
			episode_type, poster_url, enabled, last_item_at, stale_notified_at, deleted_at, created_at, updated_at
		FROM subscriptions WHERE id=?`, id)
	sub, err := scanSubscription(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return sub, err
}

func (d *DB) ListSubscriptions(ctx context.Context, enabledOnly bool) ([]model.Subscription, error) {
	query := `
		SELECT id, title, year, season, bangumi_id, mikan_id, rss_url, subgroup,
			filter_regex, exclude_regex, rename_regex, episode_offset, season_offset,
			start_episode, total_episodes, skip_existing, air_weekday,
			episode_type, poster_url, enabled, last_item_at, stale_notified_at, deleted_at, created_at, updated_at
		FROM subscriptions WHERE deleted_at IS NULL`
	if enabledOnly {
		query += ` AND enabled=1`
	}
	query += ` ORDER BY id DESC`
	rows, err := d.sql.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list subscriptions: %w", err)
	}
	defer rows.Close()

	var list []model.Subscription
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *sub)
	}
	return list, rows.Err()
}

func (d *DB) ListDeletedSubscriptions(ctx context.Context) ([]model.Subscription, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, title, year, season, bangumi_id, mikan_id, rss_url, subgroup,
			filter_regex, exclude_regex, rename_regex, episode_offset, season_offset,
			start_episode, total_episodes, skip_existing, air_weekday,
			episode_type, poster_url, enabled, last_item_at, stale_notified_at, deleted_at, created_at, updated_at
		FROM subscriptions WHERE deleted_at IS NOT NULL ORDER BY deleted_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list deleted subscriptions: %w", err)
	}
	defer rows.Close()

	var list []model.Subscription
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *sub)
	}
	return list, rows.Err()
}

func (d *DB) TorrentExists(ctx context.Context, guid string) (bool, error) {
	var exists int
	err := d.sql.QueryRowContext(ctx, `SELECT 1 FROM torrents WHERE guid=? LIMIT 1`, guid).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check torrent guid: %w", err)
	}
	return true, nil
}

func (d *DB) UpsertTorrent(ctx context.Context, rec *model.TorrentRecord) error {
	now := time.Now().UTC()
	if rec.Revision <= 0 {
		rec.Revision = 1
	}
	res, err := d.sql.ExecContext(ctx, `
		INSERT INTO torrents (guid, subscription_id, title, torrent_url, qb_hash, episode_key, revision, status, error_msg, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(guid) DO UPDATE SET
			qb_hash=excluded.qb_hash,
			episode_key=excluded.episode_key,
			revision=excluded.revision,
			status=excluded.status,
			error_msg=excluded.error_msg,
			updated_at=excluded.updated_at`,
		rec.GUID, rec.SubscriptionID, rec.Title, rec.TorrentURL, rec.QBHash, rec.EpisodeKey, rec.Revision, string(rec.Status), rec.ErrorMsg, now, now,
	)
	if err != nil {
		return fmt.Errorf("upsert torrent: %w", err)
	}
	if rec.ID == 0 {
		if id, err := res.LastInsertId(); err == nil {
			rec.ID = id
		}
	}
	rec.UpdatedAt = now
	return nil
}

func (d *DB) UpdateTorrentStatusByHash(ctx context.Context, qbHash string, status model.TorrentStatus, errMsg string) error {
	_, err := d.sql.ExecContext(ctx, `
		UPDATE torrents SET status=?, error_msg=?, updated_at=? WHERE qb_hash=?`,
		string(status), errMsg, time.Now().UTC(), qbHash,
	)
	if err != nil {
		return fmt.Errorf("update torrent status %s: %w", qbHash, err)
	}
	return nil
}

func (d *DB) GetTorrentByHash(ctx context.Context, qbHash string) (*model.TorrentRecord, error) {
	var rec model.TorrentRecord
	var status string
	err := d.sql.QueryRowContext(ctx, `
		SELECT id, guid, subscription_id, title, torrent_url, qb_hash, episode_key, revision, status, error_msg, created_at, updated_at
		FROM torrents WHERE qb_hash=? LIMIT 1`, qbHash).Scan(
		&rec.ID, &rec.GUID, &rec.SubscriptionID, &rec.Title, &rec.TorrentURL,
		&rec.QBHash, &rec.EpisodeKey, &rec.Revision, &status, &rec.ErrorMsg, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get torrent by hash: %w", err)
	}
	rec.Status = model.TorrentStatus(status)
	return &rec, nil
}

func (d *DB) MaxTorrentRevision(ctx context.Context, subscriptionID int64, episodeKey string) (int, error) {
	var maxRev int
	err := d.sql.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(revision), 0) FROM torrents
		WHERE subscription_id=? AND episode_key=? AND status != 'failed'`,
		subscriptionID, episodeKey,
	).Scan(&maxRev)
	if err != nil {
		return 0, fmt.Errorf("max torrent revision: %w", err)
	}
	return maxRev, nil
}

func (d *DB) FindLowerRevisionTorrents(ctx context.Context, subscriptionID int64, episodeKey string, revision int) ([]model.TorrentRecord, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, guid, subscription_id, title, torrent_url, qb_hash, episode_key, revision, status, error_msg, created_at, updated_at
		FROM torrents
		WHERE subscription_id=? AND episode_key=? AND revision < ? AND status != 'replaced'`,
		subscriptionID, episodeKey, revision,
	)
	if err != nil {
		return nil, fmt.Errorf("find lower revision torrents: %w", err)
	}
	defer rows.Close()

	var list []model.TorrentRecord
	for rows.Next() {
		var rec model.TorrentRecord
		var status string
		if err := rows.Scan(
			&rec.ID, &rec.GUID, &rec.SubscriptionID, &rec.Title, &rec.TorrentURL,
			&rec.QBHash, &rec.EpisodeKey, &rec.Revision, &status, &rec.ErrorMsg, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan torrent: %w", err)
		}
		rec.Status = model.TorrentStatus(status)
		list = append(list, rec)
	}
	return list, rows.Err()
}

func (d *DB) ListTorrents(ctx context.Context, limit int) ([]model.TorrentRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, guid, subscription_id, title, torrent_url, qb_hash, episode_key, revision, status, error_msg, created_at, updated_at
		FROM torrents ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list torrents: %w", err)
	}
	defer rows.Close()

	var list []model.TorrentRecord
	for rows.Next() {
		var rec model.TorrentRecord
		var status string
		if err := rows.Scan(
			&rec.ID, &rec.GUID, &rec.SubscriptionID, &rec.Title, &rec.TorrentURL,
			&rec.QBHash, &rec.EpisodeKey, &rec.Revision, &status, &rec.ErrorMsg, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan torrent: %w", err)
		}
		rec.Status = model.TorrentStatus(status)
		list = append(list, rec)
	}
	return list, rows.Err()
}

func (d *DB) AddActivityLog(ctx context.Context, action, animeTitle, detail string) error {
	_, err := d.sql.ExecContext(ctx, `
		INSERT INTO activity_logs (action, anime_title, detail, created_at) VALUES (?, ?, ?, ?)`,
		action, animeTitle, detail, time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("insert activity log: %w", err)
	}
	return nil
}

func (d *DB) ListActivityLogs(ctx context.Context, limit int) ([]model.ActivityLog, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, action, anime_title, detail, created_at
		FROM activity_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list activity logs: %w", err)
	}
	defer rows.Close()

	var list []model.ActivityLog
	for rows.Next() {
		var item model.ActivityLog
		if err := rows.Scan(&item.ID, &item.Action, &item.AnimeTitle, &item.Detail, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan activity log: %w", err)
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func (d *DB) UpdateSubscriptionFeedStatus(ctx context.Context, id int64, lastItemAt, staleNotifiedAt *time.Time) error {
	var lastVal, staleVal any
	if lastItemAt != nil {
		lastVal = lastItemAt.UTC()
	}
	if staleNotifiedAt != nil {
		staleVal = staleNotifiedAt.UTC()
	}
	_, err := d.sql.ExecContext(ctx, `
		UPDATE subscriptions SET last_item_at=?, stale_notified_at=? WHERE id=?`,
		lastVal, staleVal, id,
	)
	if err != nil {
		return fmt.Errorf("update subscription %d feed status: %w", id, err)
	}
	return nil
}

func (d *DB) UpdateSubscriptionTotalEpisodes(ctx context.Context, id int64, totalEpisodes int) error {
	_, err := d.sql.ExecContext(ctx, `UPDATE subscriptions SET total_episodes=? WHERE id=?`, totalEpisodes, id)
	if err != nil {
		return fmt.Errorf("update subscription %d total episodes: %w", id, err)
	}
	return nil
}

func (d *DB) AddNotification(ctx context.Context, level, category, title, message string, subscriptionID int64) error {
	if level == "" {
		level = "info"
	}
	if category == "" {
		category = "system"
	}
	_, err := d.sql.ExecContext(ctx, `
		INSERT INTO notifications (level, category, title, message, subscription_id, read, created_at)
		VALUES (?, ?, ?, ?, ?, 0, ?)`,
		level, category, title, message, subscriptionID, time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("insert notification: %w", err)
	}
	_, _ = d.sql.ExecContext(ctx, `
		DELETE FROM notifications WHERE id NOT IN (
			SELECT id FROM notifications ORDER BY id DESC LIMIT 200
		)`)
	return nil
}

func (d *DB) ListNotifications(ctx context.Context, unreadOnly bool, limit int) ([]model.Notification, int, error) {
	if limit <= 0 {
		limit = 100
	}
	var unreadCount int
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM notifications WHERE read=0`).Scan(&unreadCount); err != nil {
		return nil, 0, fmt.Errorf("count unread notifications: %w", err)
	}
	query := `
		SELECT id, level, category, title, message, subscription_id, read, created_at
		FROM notifications`
	if unreadOnly {
		query += ` WHERE read=0`
	}
	query += ` ORDER BY id DESC LIMIT ?`
	rows, err := d.sql.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()

	list := make([]model.Notification, 0)
	for rows.Next() {
		var n model.Notification
		var readInt int
		if err := rows.Scan(&n.ID, &n.Level, &n.Category, &n.Title, &n.Message, &n.SubscriptionID, &readInt, &n.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan notification: %w", err)
		}
		n.Read = readInt != 0
		list = append(list, n)
	}
	return list, unreadCount, rows.Err()
}

func (d *DB) MarkNotificationRead(ctx context.Context, id int64) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE notifications SET read=1 WHERE id=?`, id)
	if err != nil {
		return fmt.Errorf("mark notification %d read: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) MarkAllNotificationsRead(ctx context.Context) error {
	_, err := d.sql.ExecContext(ctx, `UPDATE notifications SET read=1 WHERE read=0`)
	if err != nil {
		return fmt.Errorf("mark all notifications read: %w", err)
	}
	return nil
}

func (d *DB) DeleteNotification(ctx context.Context, id int64) error {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM notifications WHERE id=?`, id)
	if err != nil {
		return fmt.Errorf("delete notification %d: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) ClearNotifications(ctx context.Context, clearAll bool) error {
	query := `DELETE FROM notifications WHERE read=1`
	if clearAll {
		query = `DELETE FROM notifications`
	}
	if _, err := d.sql.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("clear notifications: %w", err)
	}
	return nil
}

type TorrentEpisodeState struct {
	EpisodeKey string
	Status     model.TorrentStatus
}

func (d *DB) ListSubscriptionTorrentEpisodes(ctx context.Context) (map[int64][]TorrentEpisodeState, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT subscription_id, episode_key, status
		FROM torrents
		WHERE status IN ('renamed', 'downloading', 'pending') AND episode_key != ''`)
	if err != nil {
		return nil, fmt.Errorf("list subscription torrent episodes: %w", err)
	}
	defer rows.Close()

	res := make(map[int64][]TorrentEpisodeState)
	for rows.Next() {
		var subID int64
		var epKey, status string
		if err := rows.Scan(&subID, &epKey, &status); err != nil {
			return nil, err
		}
		res[subID] = append(res[subID], TorrentEpisodeState{
			EpisodeKey: epKey,
			Status:     model.TorrentStatus(status),
		})
	}
	return res, rows.Err()
}

func scanSubscription(s scanner) (*model.Subscription, error) {
	var sub model.Subscription
	var epType string
	var skipExisting, enabled int
	var lastItemAt, staleNotifiedAt, deletedAt sql.NullTime
	if err := s.Scan(
		&sub.ID, &sub.Title, &sub.Year, &sub.Season, &sub.BangumiID, &sub.MikanID, &sub.RSSURL, &sub.Subgroup,
		&sub.FilterRegex, &sub.ExcludeRegex, &sub.RenameRegex, &sub.EpisodeOffset, &sub.SeasonOffset,
		&sub.StartEpisode, &sub.TotalEpisodes, &skipExisting, &sub.AirWeekday,
		&epType, &sub.PosterURL, &enabled, &lastItemAt, &staleNotifiedAt, &deletedAt, &sub.CreatedAt, &sub.UpdatedAt,
	); err != nil {
		return nil, err
	}
	sub.SkipExisting = skipExisting != 0
	sub.EpisodeType = model.EpisodeType(epType)
	sub.Enabled = enabled != 0
	if lastItemAt.Valid {
		t := lastItemAt.Time.UTC()
		sub.LastItemAt = &t
	}
	if staleNotifiedAt.Valid {
		t := staleNotifiedAt.Time.UTC()
		sub.StaleNotifiedAt = &t
	}
	if deletedAt.Valid {
		t := deletedAt.Time.UTC()
		sub.DeletedAt = &t
	}
	return &sub, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
