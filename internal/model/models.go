package model

import "time"

type EpisodeType string

const (
	EpisodeTypeSeries EpisodeType = "episode"
	EpisodeTypeMovie  EpisodeType = "movie"
)

type TorrentStatus string

const (
	TorrentStatusPending     TorrentStatus = "pending"
	TorrentStatusDownloading TorrentStatus = "downloading"
	TorrentStatusRenamed     TorrentStatus = "renamed"
	TorrentStatusReplaced    TorrentStatus = "replaced"
	TorrentStatusFailed      TorrentStatus = "failed"
)

type Subscription struct {
	ID            int64       `json:"id"`
	Title         string      `json:"title"`
	Year          string      `json:"year"`
	Season        int         `json:"season"`
	BangumiID     int         `json:"bangumi_id"`
	MikanID       string      `json:"mikan_id"`
	RSSURL        string      `json:"rss_url"`
	Subgroup      string      `json:"subgroup"`
	FilterRegex   string      `json:"filter_regex"`
	ExcludeRegex  string      `json:"exclude_regex"`
	RenameRegex   string      `json:"rename_regex"`
	EpisodeOffset int         `json:"episode_offset"`
	SeasonOffset  int         `json:"season_offset"`
	StartEpisode    int              `json:"start_episode"`
	TotalEpisodes   int              `json:"total_episodes"`
	SkipExisting    bool             `json:"skip_existing"`
	AirWeekday      int              `json:"air_weekday"`
	EpisodeType     EpisodeType      `json:"episode_type"`
	PosterURL       string           `json:"poster_url"`
	Enabled         bool             `json:"enabled"`
	LastItemAt      *time.Time       `json:"last_item_at"`
	StaleNotifiedAt *time.Time       `json:"stale_notified_at"`
	DeletedAt       *time.Time       `json:"deleted_at"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
	Progress        *EpisodeProgress `json:"progress,omitempty"`
}

type EpisodeProgress struct {
	TotalEpisodes       int   `json:"total_episodes"`
	DownloadedEpisodes  []int `json:"downloaded_episodes"`
	DownloadingEpisodes []int `json:"downloading_episodes"`
	DownloadedCount     int   `json:"downloaded_count"`
	MaxEpisode          int   `json:"max_episode"`
	RemainingCount      int   `json:"remaining_count"`
}

type TorrentRecord struct {
	ID             int64         `json:"id"`
	GUID           string        `json:"guid"`
	SubscriptionID int64         `json:"subscription_id"`
	Title          string        `json:"title"`
	TorrentURL     string        `json:"torrent_url"`
	QBHash         string        `json:"qb_hash"`
	EpisodeKey     string        `json:"episode_key"`
	Revision       int           `json:"revision"`
	Status         TorrentStatus `json:"status"`
	ErrorMsg       string        `json:"error_msg"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
}

type ActivityLog struct {
	ID         int64     `json:"id"`
	Action     string    `json:"action"`
	AnimeTitle string    `json:"anime_title"`
	Detail     string    `json:"detail"`
	CreatedAt  time.Time `json:"created_at"`
}

type Notification struct {
	ID             int64     `json:"id"`
	Level          string    `json:"level"`
	Category       string    `json:"category"`
	Title          string    `json:"title"`
	Message        string    `json:"message"`
	SubscriptionID int64     `json:"subscription_id"`
	Read           bool      `json:"read"`
	CreatedAt      time.Time `json:"created_at"`
}
