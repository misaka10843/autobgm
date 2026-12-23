import type {
  ActivityLog,
  AniBTAnimeGroups,
  AniBTSearchItem,
  AniBTSeasonCatalog,
  BangumiSubject,
  CalendarDay,
  Config,
  ConfigPreviewResponse,
  DryRunItem,
  HealthResponse,
  LibraryListResponse,
  LibraryRenameItem,
  LocalEpisodeScan,
  MikanSearchItem,
  NotificationsResponse,
  NotifierConfig,
  RSSPreviewItem,
  Subscription,
  SubscriptionPayload,
  TasksStatusResponse,
  TorrentRecord,
} from './types'

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  if (init?.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  const res = await fetch(url, { ...init, headers })
  const text = await res.text()
  let data: unknown = undefined
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      if (!res.ok) {
        throw new Error(text)
      }
      throw new Error('响应数据解析失败')
    }
  }

  if (!res.ok) {
    const errMsg =
      typeof data === 'object' && data !== null && 'error' in data && typeof (data as { error?: unknown }).error === 'string'
        ? (data as { error: string }).error
        : `请求失败 (${res.status})`
    throw new Error(errMsg)
  }

  return data as T
}

export const api = {
  getHealth: () => request<HealthResponse>('/api/health'),

  listSubscriptions: () => request<Subscription[]>('/api/subscriptions'),
  listDeletedSubscriptions: () => request<Subscription[]>('/api/subscriptions?deleted=1'),
  createSubscription: (payload: SubscriptionPayload) =>
    request<Subscription>('/api/subscriptions', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateSubscription: (id: number, payload: SubscriptionPayload) =>
    request<Subscription>(`/api/subscriptions/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteSubscription: (id: number, permanent = false) =>
    request<{ ok: boolean }>(`/api/subscriptions/${id}${permanent ? '?permanent=1' : ''}`, {
      method: 'DELETE',
    }),
  restoreSubscription: (id: number) =>
    request<{ ok: boolean }>(`/api/subscriptions/${id}/restore`, {
      method: 'POST',
    }),
  emptySubscriptionTrash: () =>
    request<{ deleted: number }>('/api/subscriptions/trash', {
      method: 'DELETE',
    }),

  searchMikan: (query: string) =>
    request<MikanSearchItem[]>(`/api/mikan/search?q=${encodeURIComponent(query)}`),
  searchAniBT: (query: string, limit = 10) =>
    request<AniBTSearchItem[]>(
      `/api/anibt/search?q=${encodeURIComponent(query)}&limit=${limit}`,
    ),
  getAniBTGroups: (bgmId: number) =>
    request<AniBTAnimeGroups>(`/api/anibt/groups?bgm_id=${bgmId}`),
  getAniBTSeasons: (season?: string) =>
    request<AniBTSeasonCatalog>(
      season
        ? `/api/anibt/seasons?season=${encodeURIComponent(season)}`
        : '/api/anibt/seasons',
    ),
  searchBangumi: (query: string) =>
    request<BangumiSubject[]>(`/api/bangumi/search?q=${encodeURIComponent(query)}`),
  getBangumiCalendar: () => request<CalendarDay[]>('/api/bangumi/calendar'),
  resolveSubscription: (payload: Partial<SubscriptionPayload>) =>
    request<Subscription>('/api/subscriptions/resolve', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  scanLocalEpisodes: (payload: {
    title: string
    year: string
    season: number
    season_offset: number
    episode_type: string
    rename_regex: string
  }) =>
    request<LocalEpisodeScan>('/api/subscriptions/scan-local', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  previewRSS: (rssUrl: string, renameRegex: string) =>
    request<RSSPreviewItem[]>('/api/rss/preview', {
      method: 'POST',
      body: JSON.stringify({ rss_url: rssUrl, rename_regex: renameRegex }),
    }),

  listTorrents: () => request<TorrentRecord[]>('/api/torrents'),
  listLogs: () => request<ActivityLog[]>('/api/logs'),

  listNotifications: (unreadOnly?: boolean) =>
    request<NotificationsResponse>(unreadOnly ? '/api/notifications?unread=1' : '/api/notifications'),
  markNotificationRead: (id: number) =>
    request<{ ok: boolean }>(`/api/notifications/${id}/read`, { method: 'POST' }),
  markAllNotificationsRead: () =>
    request<{ ok: boolean }>('/api/notifications/read-all', { method: 'POST' }),
  deleteNotification: (id: number) =>
    request<{ ok: boolean }>(`/api/notifications/${id}`, { method: 'DELETE' }),
  clearNotifications: (all?: boolean) =>
    request<{ ok: boolean }>(all ? '/api/notifications?all=1' : '/api/notifications', {
      method: 'DELETE',
    }),

  getTasksStatus: () => request<TasksStatusResponse>('/api/tasks/status'),
  runRssTask: () => request<{ ok: boolean }>('/api/tasks/rss/run', { method: 'POST' }),
  runRenameTask: () => request<{ ok: boolean }>('/api/tasks/rename/run', { method: 'POST' }),

  listLibrary: (path?: string) => {
    const query = path ? `?path=${encodeURIComponent(path)}` : ''
    return request<LibraryListResponse>(`/api/library/list${query}`)
  },
  libraryDryRun: (folderPath: string, customRegex: string) =>
    request<DryRunItem[]>('/api/library/dry-run', {
      method: 'POST',
      body: JSON.stringify({
        folder_path: folderPath,
        custom_regex: customRegex,
      }),
    }),
  libraryRename: (items: LibraryRenameItem[]) =>
    request<{ renamed: number }>('/api/library/rename', {
      method: 'POST',
      body: JSON.stringify({ items }),
    }),
  deleteLibraryFile: (path: string) =>
    request<{ ok: boolean }>(`/api/library/file?path=${encodeURIComponent(path)}`, {
      method: 'DELETE',
    }),

  getConfig: () => request<Config>('/api/config'),
  updateConfig: (cfg: Config) =>
    request<Config>('/api/config', {
      method: 'PUT',
      body: JSON.stringify(cfg),
    }),
  previewConfig: (payload: {
    rename_template: string
    rss_cron: string
    rename_cron: string
    webhook_body_template: string
  }) =>
    request<ConfigPreviewResponse>('/api/config/preview', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  testNotifier: (cfg: NotifierConfig) =>
    request<{ ok?: boolean; error?: string }>('/api/notifier/test', {
      method: 'POST',
      body: JSON.stringify(cfg),
    }),
}
