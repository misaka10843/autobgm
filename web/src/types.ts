export type EpisodeType = 'episode' | 'movie'

export type TorrentStatus = 'pending' | 'downloading' | 'renamed' | 'replaced' | 'failed'

export interface HealthResponse {
  ok: boolean
  qbittorrent: {
    connected: boolean
    error: string
  }
}

export interface EpisodeProgress {
  total_episodes: number
  downloaded_episodes: number[]
  downloading_episodes: number[]
  downloaded_count: number
  max_episode: number
  remaining_count: number
}

export interface Subscription {
  id: number
  title: string
  year: string
  season: number
  bangumi_id: number
  mikan_id: string
  rss_url: string
  subgroup: string
  filter_regex: string
  exclude_regex: string
  rename_regex: string
  episode_offset: number
  season_offset: number
  start_episode: number
  total_episodes: number
  skip_existing: boolean
  air_weekday: number
  episode_type: EpisodeType
  poster_url: string
  enabled: boolean
  last_item_at?: string | null
  stale_notified_at?: string | null
  deleted_at?: string | null
  created_at?: string
  updated_at?: string
  progress?: EpisodeProgress
}

export type SubscriptionPayload = Omit<
  Subscription,
  'id' | 'last_item_at' | 'stale_notified_at' | 'deleted_at' | 'created_at' | 'updated_at' | 'progress'
> & {
  id?: number
}

export interface MikanSearchItem {
  mikan_id: string
  title: string
  cover: string
  subgroup: string
  subgroup_id: string
  rss_url: string
  bangumi_id: number
  year?: string
  air_weekday?: number
  total_episodes?: number
  episode_count?: number
  latest_published_at?: string
}

export interface BangumiSubject {
  id: number
  name: string
  name_cn: string
  date: string
  year: string
  total_episodes?: number
  poster_url: string
  air_weekday: number
}

export interface CalendarDay {
  weekday: number
  label: string
  items: BangumiSubject[]
}

export interface RSSPreviewItem {
  title: string
  guid: string
  season: number
  episode: string
  episode_num: number
  revision: number
  is_collection: boolean
  pub_date: string
}

export interface LocalEpisodeScan {
  folder: string
  exists: boolean
  episodes: number[]
  max_episode: number
  missing: number[]
}

export interface TorrentRecord {
  id: number
  guid: string
  subscription_id: number
  title: string
  torrent_url: string
  qb_hash: string
  status: TorrentStatus
  error_msg: string
  created_at: string
  updated_at: string
}

export interface ActivityLog {
  id: number
  action: string
  anime_title: string
  detail: string
  created_at: string
}

export interface TaskStatus {
  last_run: string
  status: string
  error: string
  running: boolean
}

export interface TasksStatusResponse {
  rss: TaskStatus
  rename: TaskStatus
}

export interface LibraryFolder {
  name: string
  path: string
  is_compliant: boolean
  needs_rename: boolean
}

export interface LibraryListResponse {
  path: string
  folders: LibraryFolder[]
}

export interface DryRunItem {
  original_name: string
  relative_path: string
  full_path: string
  new_name: string
  target_path: string
  target_dir: string
  season: number
  episode: string
  ext: string
  status: string
  conflict: boolean
}

export interface LibraryRenameItem {
  full_path: string
  target_path: string
}

export interface ServerConfig {
  host: string
  port: number
}

export interface DatabaseConfig {
  path: string
}

export interface QBittorrentConfig {
  host: string
  username: string
  password: string
  category: string
  download_path: string
  media_path: string
  local_media_path: string
}

export interface RenameConfig {
  template: string
  include_subtitles: boolean
}

export interface AniBTSearchItem {
  bgm_id: number
  name: string
  name_cn: string
  date: string
  year: string
  image: string
  rating: number
  total_episodes: number
  season_year: number
}

export interface AniBTGroupInfo {
  group_id: string
  slug: string
  name: string
  status: string
  total_releases: number
  published_episodes: number[]
  progress_episodes: number[]
  rss_url: string
}

export interface AniBTAnimeGroups {
  bgm_id: number
  title: string
  japanese_title: string
  series_number_map: { series_from: number; series_to: number; episode_from: number }[]
  suggested_episode_offset: number
  groups: AniBTGroupInfo[]
}

export interface AniBTSeasonAnimeItem {
  bgm_id: number
  title: string
  japanese_title: string
  cover: string
  format: string
  rating: number
  episodes: number
  airing_at: number
  schedule_status: string
  weekday: number
  weekday_label: string
  rss_release_count: number
  has_release: boolean
  season_year: number
  season_label: string
  premiere_date: string
}

export interface AniBTSeasonWeekday {
  weekday: number
  label: string
  animes: AniBTSeasonAnimeItem[]
}

export interface AniBTSeasonCatalog {
  current_season: string
  requested_season: string
  available_seasons: string[]
  by_weekday: AniBTSeasonWeekday[]
}

export interface MikanConfig {
  hosts: string[]
  proxy: string
}

export interface AniBTConfig {
  base_url: string
  proxy: string
}

export interface BangumiConfig {
  base_url: string
  access_token: string
}

export interface SchedulerConfig {
  rss_cron: string
  rename_cron: string
  stale_days: number
}

export interface NotificationItem {
  id: number
  level: string
  category: string
  title: string
  message: string
  subscription_id: number
  read: boolean
  created_at: string
}

export interface NotificationsResponse {
  items: NotificationItem[]
  unread_count: number
}

export interface NotifierConfig {
  enabled: boolean
  method: string
  url: string
  headers: Record<string, string>
  body_template: string
  events: string[]
}

export interface Config {
  server: ServerConfig
  database: DatabaseConfig
  qbittorrent: QBittorrentConfig
  rename: RenameConfig
  mikan: MikanConfig
  anibt: AniBTConfig
  bangumi: BangumiConfig
  scheduler: SchedulerConfig
  notifier: NotifierConfig
}

export interface ConfigPreviewResponse {
  rename_preview: string
  rename_error: string
  rss_next_runs: string[]
  rss_cron_error: string
  rename_next_runs: string[]
  rename_cron_error: string
  webhook_preview: string
  webhook_error: string
}
