<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  MoeAlert,
  MoeBadge,
  MoeButton,
  MoeCard,
  MoeEmptyState,
  MoePageHeading,
  MoeStatGrid,
  MoeStatusIndicator,
  MoeTable,
  type MoeIconName,
  type MoeTableColumn,
} from '@moetopia/ui'
import { RefreshCw, Play, FolderSync } from '@lucide/vue'
import { api } from '../api'
import { useToast } from '../composables/useToast'
import type { ActivityLog, HealthResponse, Subscription, TasksStatusResponse, TorrentRecord } from '../types'
import { actionColor, errorMessage, formatTime } from '../utils/format'

const toast = useToast()

const loading = ref(true)
const runningRss = ref(false)
const runningRename = ref(false)

const health = ref<HealthResponse | null>(null)
const subscriptions = ref<Subscription[]>([])
const torrents = ref<TorrentRecord[]>([])
const logs = ref<ActivityLog[]>([])
const tasks = ref<TasksStatusResponse | null>(null)

const stats = computed<{ id: string; label: string; value: string; description: string; icon: MoeIconName }[]>(() => {
  const activeSubs = subscriptions.value.filter((s) => s.enabled).length
  const renamedCount = torrents.value.filter((t) => t.status === 'renamed').length
  const failedCount = torrents.value.filter((t) => t.status === 'failed').length
  return [
    {
      id: 'qb',
      label: 'qBittorrent 状态',
      value: health.value?.qbittorrent.connected ? '已连接' : '未连接',
      description: health.value?.qbittorrent.connected
        ? '下载器通讯正常'
        : health.value?.qbittorrent.error || '请检查系统设置中的连接配置',
      icon: 'activity',
    },
    {
      id: 'subs',
      label: '追番订阅',
      value: String(subscriptions.value.length),
      description: `已启用 ${activeSubs} 个订阅`,
      icon: 'layers',
    },
    {
      id: 'torrents',
      label: '种子记录',
      value: String(torrents.value.length),
      description: `已整理 ${renamedCount} · 失败 ${failedCount}`,
      icon: 'grid',
    },
    {
      id: 'logs',
      label: '近期日志',
      value: String(logs.value.length),
      description: logs.value[0] ? `最新：${formatTime(logs.value[0].created_at)}` : '暂无活动记录',
      icon: 'bell',
    },
  ]
})

type ActivityRow = ActivityLog & Record<string, unknown>

const recentLogs = computed<ActivityRow[]>(() => logs.value.slice(0, 10) as ActivityRow[])

const logColumns: MoeTableColumn[] = [
  { key: 'created_at', label: '时间' },
  { key: 'action', label: '动作' },
  { key: 'anime_title', label: '番剧' },
  { key: 'detail', label: '详情' },
]

function taskState(status?: { running: boolean; status: string; error: string }): 'positive' | 'negative' | 'pending' {
  if (!status) return 'pending'
  if (status.running) return 'pending'
  if (status.error || status.status === 'error' || status.status === 'failed') return 'negative'
  if (status.status === 'ok' || status.status === 'success') return 'positive'
  return 'pending'
}

function taskLabel(status?: { running: boolean; status: string; error: string }): string {
  if (!status) return '未知'
  if (status.running) return '运行中'
  if (status.error || status.status === 'error' || status.status === 'failed') return '异常'
  if (status.status === 'ok' || status.status === 'success') return '正常'
  return status.status || '空闲'
}

async function loadAll() {
  loading.value = true
  try {
    const [h, subs, tors, actLogs, taskStatus] = await Promise.all([
      api.getHealth().catch((err) => ({ ok: false, qbittorrent: { connected: false, error: errorMessage(err) } })),
      api.listSubscriptions(),
      api.listTorrents(),
      api.listLogs(),
      api.getTasksStatus(),
    ])
    health.value = h
    subscriptions.value = subs ?? []
    torrents.value = tors ?? []
    logs.value = actLogs ?? []
    tasks.value = taskStatus
  } catch (err) {
    toast.error('加载概览数据失败', errorMessage(err))
  } finally {
    loading.value = false
  }
}

async function triggerRss() {
  runningRss.value = true
  try {
    await api.runRssTask()
    toast.success('已触发 RSS 同步任务')
    await loadAll()
  } catch (err) {
    toast.error('触发 RSS 同步失败', errorMessage(err))
  } finally {
    runningRss.value = false
  }
}

async function triggerRename() {
  runningRename.value = true
  try {
    await api.runRenameTask()
    toast.success('已触发重命名整理任务')
    await loadAll()
  } catch (err) {
    toast.error('触发重命名任务失败', errorMessage(err))
  } finally {
    runningRename.value = false
  }
}

onMounted(loadAll)
</script>

<template>
  <div class="grid gap-6">
    <MoePageHeading
      title="概览"
      description="查看 qBittorrent 连接状态、订阅与种子统计，以及定时任务执行情况。"
    >
      <template #actions>
        <MoeButton variant="bordered" color="default" :loading="loading" @click="loadAll">
          <RefreshCw class="size-4" />
          刷新
        </MoeButton>
        <MoeButton color="primary" :loading="runningRss" @click="triggerRss">
          <Play class="size-4" />
          立即同步 RSS
        </MoeButton>
        <MoeButton variant="flat" color="secondary" :loading="runningRename" @click="triggerRename">
          <FolderSync class="size-4" />
          立即执行重命名
        </MoeButton>
      </template>
    </MoePageHeading>

    <MoeAlert
      v-if="health && !health.qbittorrent.connected"
      title="qBittorrent 当前未连接"
      color="warning"
      announce
    >
      {{ health.qbittorrent.error || '无法连接到 qBittorrent WebUI，请前往「系统设置」检查地址与凭据。' }}
    </MoeAlert>

    <MoeStatGrid :items="stats" />

    <div class="grid gap-4 lg:grid-cols-2">
      <MoeCard title="RSS 订阅同步" description="定时抓取 Mikan / RSS 源并推送新番种子到 qBittorrent">
        <div class="grid gap-3 text-sm">
          <div class="flex items-center justify-between gap-2">
            <span class="text-muted">运行状态</span>
            <MoeStatusIndicator
              :state="taskState(tasks?.rss)"
              :label="taskLabel(tasks?.rss)"
            />
          </div>
          <div class="flex items-center justify-between gap-2">
            <span class="text-muted">上次运行</span>
            <span class="font-medium">{{ formatTime(tasks?.rss?.last_run) }}</span>
          </div>
          <p v-if="tasks?.rss?.error" class="rounded-lg bg-surface-raised p-2.5 text-xs text-danger">
            {{ tasks.rss.error }}
          </p>
        </div>
        <template #footer>
          <div class="flex justify-end">
            <MoeButton size="sm" variant="flat" color="primary" :loading="runningRss" @click="triggerRss">
              立即同步 RSS
            </MoeButton>
          </div>
        </template>
      </MoeCard>

      <MoeCard title="自动重命名与 NFO" description="扫描已完成下载，按 Jellyfin 规范整理并写入 tvshow.nfo">
        <div class="grid gap-3 text-sm">
          <div class="flex items-center justify-between gap-2">
            <span class="text-muted">运行状态</span>
            <MoeStatusIndicator
              :state="taskState(tasks?.rename)"
              :label="taskLabel(tasks?.rename)"
            />
          </div>
          <div class="flex items-center justify-between gap-2">
            <span class="text-muted">上次运行</span>
            <span class="font-medium">{{ formatTime(tasks?.rename?.last_run) }}</span>
          </div>
          <p v-if="tasks?.rename?.error" class="rounded-lg bg-surface-raised p-2.5 text-xs text-danger">
            {{ tasks.rename.error }}
          </p>
        </div>
        <template #footer>
          <div class="flex justify-end">
            <MoeButton size="sm" variant="flat" color="secondary" :loading="runningRename" @click="triggerRename">
              立即执行重命名
            </MoeButton>
          </div>
        </template>
      </MoeCard>
    </div>

    <MoeCard title="近期活动日志" description="最近 10 条自动化处理记录" padding="none">
      <div v-if="!loading && recentLogs.length === 0" class="p-6">
        <MoeEmptyState title="暂无活动日志" description="触发 RSS 同步或重命名任务后，这里会显示执行记录。" />
      </div>
      <MoeTable
        v-else
        caption="近期活动日志"
        :columns="logColumns"
        :rows="recentLogs"
        row-key="id"
        :loading="loading"
        empty-title="暂无活动日志"
      >
        <template #cell-created_at="{ row }">
          <span class="whitespace-nowrap text-xs text-muted">{{ formatTime(row.created_at) }}</span>
        </template>
        <template #cell-action="{ row }">
          <MoeBadge :color="actionColor(row.action)">{{ row.action }}</MoeBadge>
        </template>
        <template #cell-anime_title="{ row }">
          <span class="font-medium">{{ row.anime_title || '—' }}</span>
        </template>
        <template #cell-detail="{ row }">
          <span class="text-sm text-muted">{{ row.detail || '—' }}</span>
        </template>
      </MoeTable>
    </MoeCard>
  </div>
</template>
