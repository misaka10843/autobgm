<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  MoeBadge,
  MoeButton,
  MoeCard,
  MoeInput,
  MoePageHeading,
  MoeTable,
  MoeTabs,
  type MoeOption,
  type MoeTableColumn,
} from '@moetopia/ui'
import { RefreshCw } from '@lucide/vue'
import { api } from '../api'
import { useToast } from '../composables/useToast'
import type { ActivityLog, TorrentRecord } from '../types'
import { actionColor, errorMessage, formatTime, torrentStatusColor, torrentStatusLabel } from '../utils/format'

const toast = useToast()

const activeTab = ref('torrents')
const loading = ref(true)
const searchText = ref('')
const torrents = ref<TorrentRecord[]>([])
const logs = ref<ActivityLog[]>([])

const tabItems: MoeOption[] = [
  { value: 'torrents', label: '下载记录' },
  { value: 'logs', label: '活动日志' },
]

const torrentColumns: MoeTableColumn[] = [
  { key: 'title', label: '种子标题' },
  { key: 'status', label: '状态' },
  { key: 'qb_hash', label: 'Hash' },
  { key: 'updated_at', label: '更新时间' },
  { key: 'error_msg', label: '备注 / 错误' },
]

const logColumns: MoeTableColumn[] = [
  { key: 'created_at', label: '时间' },
  { key: 'action', label: '动作' },
  { key: 'anime_title', label: '番剧' },
  { key: 'detail', label: '详情' },
]

type TorrentRow = TorrentRecord & Record<string, unknown>
type ActivityRow = ActivityLog & Record<string, unknown>

const filteredTorrents = computed<TorrentRow[]>(() => {
  const q = searchText.value.trim().toLowerCase()
  const list = q
    ? torrents.value.filter(
        (t) =>
          t.title.toLowerCase().includes(q) ||
          t.qb_hash.toLowerCase().includes(q) ||
          t.status.toLowerCase().includes(q),
      )
    : torrents.value
  return list as TorrentRow[]
})

const filteredLogs = computed<ActivityRow[]>(() => {
  const q = searchText.value.trim().toLowerCase()
  const list = q
    ? logs.value.filter(
        (l) =>
          l.action.toLowerCase().includes(q) ||
          l.anime_title.toLowerCase().includes(q) ||
          l.detail.toLowerCase().includes(q),
      )
    : logs.value
  return list as ActivityRow[]
})

async function loadData() {
  loading.value = true
  try {
    const [tors, actLogs] = await Promise.all([api.listTorrents(), api.listLogs()])
    torrents.value = tors ?? []
    logs.value = actLogs ?? []
  } catch (err) {
    toast.error('加载记录失败', errorMessage(err))
  } finally {
    loading.value = false
  }
}

onMounted(loadData)
</script>

<template>
  <div class="grid gap-6">
    <MoePageHeading
      title="下载与日志"
      description="追踪 RSS 推送到 qBittorrent 的种子状态以及系统自动化活动日志。"
    >
      <template #actions>
        <MoeButton variant="bordered" color="default" :loading="loading" @click="loadData">
          <RefreshCw class="size-4" />
          刷新
        </MoeButton>
      </template>
    </MoePageHeading>

    <MoeCard padding="md">
      <div class="mb-4 max-w-sm">
        <MoeInput
          v-model="searchText"
          label="筛选关键字"
          placeholder="搜索标题、Hash、番剧或动作..."
          type="search"
          size="sm"
        />
      </div>

      <MoeTabs v-model="activeTab" label="记录类型" :items="tabItems" variant="underline">
        <template #torrents>
          <MoeTable
            caption="种子下载记录"
            :columns="torrentColumns"
            :rows="filteredTorrents"
            row-key="id"
            :loading="loading"
            empty-title="暂无种子记录"
            empty-description="RSS 同步发现新剧集后将在此显示推送记录。"
          >
            <template #cell-title="{ row }">
              <div class="max-w-md truncate font-medium" :title="row.title">{{ row.title }}</div>
            </template>
            <template #cell-status="{ row }">
              <MoeBadge :color="torrentStatusColor(row.status)">
                {{ torrentStatusLabel(row.status) }}
              </MoeBadge>
            </template>
            <template #cell-qb_hash="{ row }">
              <span class="text-xs text-muted autobgm-mono">
                {{ row.qb_hash ? row.qb_hash.slice(0, 10) : '—' }}
              </span>
            </template>
            <template #cell-updated_at="{ row }">
              <span class="whitespace-nowrap text-xs text-muted">{{ formatTime(row.updated_at) }}</span>
            </template>
            <template #cell-error_msg="{ row }">
              <span v-if="row.error_msg" class="text-xs text-danger">{{ row.error_msg }}</span>
              <span v-else class="text-xs text-muted">—</span>
            </template>
          </MoeTable>
        </template>

        <template #logs>
          <MoeTable
            caption="系统活动日志"
            :columns="logColumns"
            :rows="filteredLogs"
            row-key="id"
            :loading="loading"
            empty-title="暂无活动日志"
            empty-description="系统运行过程中的同步、重命名和错误日志将记录于此。"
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
        </template>
      </MoeTabs>
    </MoeCard>
  </div>
</template>
