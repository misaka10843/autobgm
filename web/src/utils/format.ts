import type { MoeColor } from '@moetopia/ui'
import type { TorrentStatus } from '../types'

export function formatTime(value?: string): string {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getFullYear() <= 1970) {
    return '尚未运行'
  }
  return new Intl.DateTimeFormat('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(date)
}

export function torrentStatusLabel(status: TorrentStatus): string {
  switch (status) {
    case 'pending':
      return '待处理'
    case 'downloading':
      return '下载中'
    case 'renamed':
      return '已整理'
    case 'replaced':
      return '已替换'
    case 'failed':
      return '失败'
    default:
      return status
  }
}

export function torrentStatusColor(status: TorrentStatus): MoeColor {
  switch (status) {
    case 'pending':
      return 'warning'
    case 'downloading':
      return 'info'
    case 'renamed':
      return 'success'
    case 'replaced':
      return 'default'
    case 'failed':
      return 'danger'
    default:
      return 'default'
  }
}

export function actionColor(action: string): MoeColor {
  const lower = action.toLowerCase()
  if (lower.includes('error') || lower.includes('fail')) return 'danger'
  if (lower.includes('upgrade')) return 'warning'
  if (lower.includes('rename') || lower.includes('nfo')) return 'success'
  if (lower.includes('download') || lower.includes('rss')) return 'info'
  return 'default'
}

export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message
  return String(err)
}
