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
			start_episode, skip_existing, air_weekday,
			episode_type, poster_url, enabled, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sub.Title, sub.Year, sub.Season, sub.BangumiID, sub.MikanID, sub.RSSURL, sub.Subgroup,
		sub.FilterRegex, sub.ExcludeRegex, sub.RenameRegex, sub.EpisodeOffset, sub.SeasonOffset,
		sub.StartEpisode, boolToInt(sub.SkipExisting), sub.AirWeekday,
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
			start_episode=?, skip_existing=?, air_weekday=?,
			episode_type=?, poster_url=?, enabled=?, updated_at=?
		WHERE id=?`,
		sub.Title, sub.Year, sub.Season, sub.BangumiID, sub.MikanID, sub.RSSURL, sub.Subgroup,
		sub.FilterRegex, sub.ExcludeRegex, sub.RenameRegex, sub.EpisodeOffset, sub.SeasonOffset,
		sub.StartEpisode, boolToInt(sub.SkipExisting), sub.AirWeekday,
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
	res, err := d.sql.ExecContext(ctx, `DELETE FROM subscriptions WHERE id=?`, id)
	if err != nil {
		return fmt.Errorf("delete subscription %d: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete subscription rows affected: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) GetSubscription(ctx context.Context, id int64) (*model.Subscription, error) {
	row := d.sql.QueryRowContext(ctx, `
		SELECT id, title, year, season, bangumi_id, mikan_id, rss_url, subgroup,
			filter_regex, exclude_regex, rename_regex, episode_offset, season_offset,
			start_episode, skip_existing, air_weekday,
			episode_type, poster_url, enabled, created_at, updated_at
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
			start_episode, skip_existing, air_weekday,
			episode_type, poster_url, enabled, created_at, updated_at
		FROM subscriptions`
	if enabledOnly {
		query += ` WHERE enabled=1`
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

func scanSubscription(s scanner) (*model.Subscription, error) {
	var sub model.Subscription
	var epType string
	var skipExisting, enabled int
	if err := s.Scan(
		&sub.ID, &sub.Title, &sub.Year, &sub.Season, &sub.BangumiID, &sub.MikanID, &sub.RSSURL, &sub.Subgroup,
		&sub.FilterRegex, &sub.ExcludeRegex, &sub.RenameRegex, &sub.EpisodeOffset, &sub.SeasonOffset,
		&sub.StartEpisode, &skipExisting, &sub.AirWeekday,
		&epType, &sub.PosterURL, &enabled, &sub.CreatedAt, &sub.UpdatedAt,
	); err != nil {
		return nil, err
	}
	sub.SkipExisting = skipExisting != 0
	sub.EpisodeType = model.EpisodeType(epType)
	sub.Enabled = enabled != 0
	return &sub, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
