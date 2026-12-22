import type {
  ActivityLog,
  BangumiSubject,
  Config,
  DryRunItem,
  HealthResponse,
  LibraryRenameItem,
  MikanSearchItem,
  NotifierConfig,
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
  deleteSubscription: (id: number) =>
    request<{ ok: boolean }>(`/api/subscriptions/${id}`, {
      method: 'DELETE',
    }),

  searchMikan: (query: string) =>
    request<MikanSearchItem[]>(`/api/mikan/search?q=${encodeURIComponent(query)}`),
  searchBangumi: (query: string) =>
    request<BangumiSubject[]>(`/api/bangumi/search?q=${encodeURIComponent(query)}`),

  listTorrents: () => request<TorrentRecord[]>('/api/torrents'),
  listLogs: () => request<ActivityLog[]>('/api/logs'),

  getTasksStatus: () => request<TasksStatusResponse>('/api/tasks/status'),
  runRssTask: () => request<{ ok: boolean }>('/api/tasks/rss/run', { method: 'POST' }),
  runRenameTask: () => request<{ ok: boolean }>('/api/tasks/rename/run', { method: 'POST' }),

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

  getConfig: () => request<Config>('/api/config'),
  updateConfig: (cfg: Config) =>
    request<Config>('/api/config', {
      method: 'PUT',
      body: JSON.stringify(cfg),
    }),
  testNotifier: (cfg: NotifierConfig) =>
    request<{ ok?: boolean; error?: string }>('/api/notifier/test', {
      method: 'POST',
      body: JSON.stringify(cfg),
    }),
}
