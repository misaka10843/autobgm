<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  MoeAlert,
  MoeBadge,
  MoeButton,
  MoeCard,
  MoeEmptyState,
  MoeInput,
  MoePageHeading,
  MoeTable,
  type MoeTableColumn,
} from '@moetopia/ui'
import { Eye, CheckCircle2, ArrowRight } from '@lucide/vue'
import { api } from '../api'
import { useToast } from '../composables/useToast'
import type { DryRunItem } from '../types'
import { errorMessage } from '../utils/format'

const toast = useToast()

const folderPath = ref('')
const customRegex = ref('')
const previewing = ref(false)
const executing = ref(false)
const items = ref<DryRunItem[]>([])
const hasPreviewed = ref(false)

type DryRunRow = DryRunItem & Record<string, unknown>

const rows = computed<DryRunRow[]>(() => items.value as DryRunRow[])

const actionableItems = computed(() =>
  items.value.filter(
    (item) =>
      !item.conflict &&
      item.target_path &&
      item.target_path !== item.full_path &&
      item.status !== 'skipped' &&
      item.status !== 'unchanged',
  ),
)

const conflictCount = computed(() => items.value.filter((i) => i.conflict).length)

const columns: MoeTableColumn[] = [
  { key: 'original_name', label: '原文件名' },
  { key: 'arrow', label: '' },
  { key: 'new_name', label: '目标文件名' },
  { key: 'episode_info', label: '季 / 集' },
  { key: 'status', label: '状态' },
]

function statusColor(item: DryRunItem) {
  if (item.conflict) return 'danger'
  if (item.status === 'ready' || item.status === 'ok' || item.status === 'rename') return 'success'
  if (item.status === 'skipped' || item.status === 'unchanged') return 'default'
  return 'warning'
}

function statusText(item: DryRunItem) {
  if (item.conflict) return '目标冲突'
  if (item.status === 'ready' || item.status === 'ok' || item.status === 'rename') return '可重命名'
  if (item.status === 'skipped' || item.status === 'unchanged') return '已跳过'
  return item.status || '待处理'
}

async function runDryRun() {
  if (!folderPath.value.trim()) {
    toast.warning('请先填写需要整理的本地文件夹路径')
    return
  }
  previewing.value = true
  try {
    items.value = (await api.libraryDryRun(folderPath.value.trim(), customRegex.value.trim())) ?? []
    hasPreviewed.value = true
    if (items.value.length === 0) {
      toast.info('该目录下未发现可整理的媒体文件')
    } else {
      toast.success(`预览完成，共扫描 ${items.value.length} 个文件`)
    }
  } catch (err) {
    toast.error('预览重命名失败', errorMessage(err))
  } finally {
    previewing.value = false
  }
}

async function executeRename() {
  const payload = actionableItems.value.map((item) => ({
    full_path: item.full_path,
    target_path: item.target_path,
  }))
  if (payload.length === 0) {
    toast.warning('没有可执行的重命名条目')
    return
  }
  if (!window.confirm(`确认执行重命名？将处理 ${payload.length} 个文件（自动跳过冲突项）。`)) {
    return
  }
  executing.value = true
  try {
    const res = await api.libraryRename(payload)
    toast.success(`重命名完成，成功处理 ${res.renamed} 个文件`)
    await runDryRun()
  } catch (err) {
    toast.error('执行重命名失败', errorMessage(err))
  } finally {
    executing.value = false
  }
}

onMounted(async () => {
  try {
    const cfg = await api.getConfig()
    if (cfg?.qbittorrent?.local_media_path && !folderPath.value) {
      folderPath.value = cfg.qbittorrent.local_media_path
    }
  } catch {
    // ignore initial default prefill failure
  }
})
</script>

<template>
  <div class="grid gap-6">
    <MoePageHeading
      title="本地库整理"
      description="扫描本地番剧目录，使用内置规则或自定义正则批量预览并重命名为 Jellyfin 规范格式。"
    />

    <MoeCard title="扫描参数" layout="form">
      <form class="grid gap-4" @submit.prevent="runDryRun">
        <div class="grid gap-4 md:grid-cols-2">
          <MoeInput
            v-model="folderPath"
            label="本地目录路径 *"
            placeholder="例如：/media/Anime/葬送的芙莉莲 (2023)/Season 01"
            description="服务端可访问的本地媒体目录路径"
          />
          <MoeInput
            v-model="customRegex"
            label="自定义集数正则（可选）"
            placeholder="留空则使用默认解析器，例如：\[(\d{2})\]"
            description="支持命名捕获组 (?P<ep>\d+) 或首个数字捕获组"
          />
        </div>

        <div class="flex flex-wrap items-center gap-2 pt-1">
          <MoeButton type="submit" color="primary" :loading="previewing">
            <Eye class="size-4" />
            预览重命名
          </MoeButton>
          <MoeButton
            type="button"
            variant="flat"
            color="success"
            :disabled="actionableItems.length === 0"
            :loading="executing"
            @click="executeRename"
          >
            <CheckCircle2 class="size-4" />
            执行重命名 ({{ actionableItems.length }})
          </MoeButton>
        </div>
      </form>
    </MoeCard>

    <MoeAlert v-if="conflictCount > 0" title="检测到目标文件名冲突" color="warning">
      共有 {{ conflictCount }} 个条目存在目标文件冲突，执行重命名时将自动跳过冲突项，请调整自定义正则或手动排查。
    </MoeAlert>

    <MoeCard title="重命名预览" description="核对原文件名与目标文件名后再执行实际操作" padding="none">
      <div v-if="!hasPreviewed && !previewing" class="p-6">
        <MoeEmptyState
          title="尚未生成预览"
          description="输入本地目录路径后点击「预览重命名」，系统将只读扫描并展示映射结果。"
          icon="layers"
        />
      </div>
      <MoeTable
        v-else
        caption="本地库重命名预览"
        :columns="columns"
        :rows="rows"
        row-key="full_path"
        :loading="previewing"
        empty-title="未扫描到媒体文件"
        empty-description="请确认目录路径是否正确，或该目录下包含支持的视频/字幕文件。"
      >
        <template #cell-original_name="{ row }">
          <span class="block max-w-xs truncate text-xs autobgm-mono" :title="row.full_path">
            {{ row.original_name }}
          </span>
        </template>
        <template #cell-arrow>
          <ArrowRight class="size-4 text-muted" />
        </template>
        <template #cell-new_name="{ row }">
          <span
            class="block max-w-xs truncate text-xs font-medium autobgm-mono"
            :class="row.conflict ? 'text-danger' : ''"
            :title="row.target_path"
          >
            {{ row.new_name || '—' }}
          </span>
        </template>
        <template #cell-episode_info="{ row }">
          <MoeBadge color="secondary">
            S{{ String(row.season || 1).padStart(2, '0') }}E{{ String(row.episode || 0).padStart(2, '0') }}
          </MoeBadge>
        </template>
        <template #cell-status="{ row }">
          <MoeBadge :color="statusColor(row)">{{ statusText(row) }}</MoeBadge>
        </template>
      </MoeTable>
    </MoeCard>
  </div>
</template>
