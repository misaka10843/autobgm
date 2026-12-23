<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  MoeAlert,
  MoeAlertDialog,
  MoeBadge,
  MoeButton,
  MoeCard,
  MoeCheckbox,
  MoeDialog,
  MoeEmptyState,
  MoeInput,
  MoePageHeading,
} from '@moetopia/ui'
import {
  AlertCircle,
  CheckCircle2,
  Folder,
  FolderOpen,
  ScanSearch,
  Sparkles,
  Trash2,
} from '@lucide/vue'
import { api } from '../api'
import { useToast } from '../composables/useToast'
import type { DryRunItem, LibraryFolder } from '../types'
import { errorMessage } from '../utils/format'

interface EditableDryRunItem extends DryRunItem {
  manualSeason: string
  manualEpisode: string
}

const toast = useToast()

const customPath = ref('')
const loading = ref(false)
const folders = ref<LibraryFolder[]>([])
const scanned = ref(false)

const previewOpen = ref(false)
const previewLoading = ref(false)
const previewProcessing = ref(false)
const previewRegex = ref('auto')
const targetFolder = ref<LibraryFolder | null>(null)
const results = ref<EditableDryRunItem[]>([])
const selectedToDelete = ref<string[]>([])

const confirmOpen = ref(false)
const confirmPending = ref(false)
const confirmTitle = ref('')
const confirmDesc = ref('')
const confirmLabel = ref('确认删除')
let confirmAction: (() => Promise<void>) | null = null

function openConfirm(title: string, description: string, label: string, action: () => Promise<void>) {
  confirmTitle.value = title
  confirmDesc.value = description
  confirmLabel.value = label
  confirmAction = action
  confirmOpen.value = true
}

async function runConfirm() {
  if (!confirmAction) {
    confirmOpen.value = false
    return
  }
  confirmPending.value = true
  try {
    await confirmAction()
    confirmOpen.value = false
  } finally {
    confirmPending.value = false
    confirmAction = null
  }
}

const allSelected = computed(() => {
  return results.value.length > 0 && selectedToDelete.value.length === results.value.length
})

const hasInvalidItems = computed(() => {
  return results.value.some((item) => item.status !== 'ok')
})

function toggleAllSelect(checked: boolean | 'indeterminate') {
  if (checked === true) {
    selectedToDelete.value = results.value.map((r) => r.full_path)
  } else {
    selectedToDelete.value = []
  }
}

function isRowSelected(fullPath: string) {
  return selectedToDelete.value.includes(fullPath)
}

function toggleRowSelect(fullPath: string, checked: boolean | 'indeterminate') {
  if (checked === true) {
    if (!selectedToDelete.value.includes(fullPath)) {
      selectedToDelete.value = [...selectedToDelete.value, fullPath]
    }
  } else {
    selectedToDelete.value = selectedToDelete.value.filter((p) => p !== fullPath)
  }
}

function recomputeConflicts() {
  const counts = new Map<string, number>()
  for (const item of results.value) {
    if (item.status === 'ok' && item.target_path) {
      counts.set(item.target_path, (counts.get(item.target_path) ?? 0) + 1)
    }
  }
  for (const item of results.value) {
    item.conflict = item.status === 'ok' && (counts.get(item.target_path) ?? 0) > 1
  }
}

function targetFolderLabel(item: EditableDryRunItem) {
  const normalized = item.target_path.replace(/\\/g, '/')
  const parts = normalized.split('/')
  if (parts.length >= 2) {
    return parts[parts.length - 2]
  }
  return item.season === 0 ? 'Specials' : `Season ${item.season}`
}

async function loadLibrary() {
  loading.value = true
  try {
    const res = await api.listLibrary(customPath.value.trim() || undefined)
    folders.value = res.folders ?? []
    scanned.value = true
    if (!customPath.value.trim() && res.path) {
      customPath.value = res.path
    }
  } catch (err) {
    toast.error('扫描媒体库失败', errorMessage(err))
  } finally {
    loading.value = false
  }
}

function openPreview(folder: LibraryFolder) {
  targetFolder.value = folder
  previewRegex.value = 'auto'
  selectedToDelete.value = []
  previewOpen.value = true
  void runPreview()
}

async function runPreview() {
  if (!targetFolder.value) return
  previewLoading.value = true
  selectedToDelete.value = []
  try {
    const regex = previewRegex.value.trim() || 'auto'
    const items = (await api.libraryDryRun(targetFolder.value.path, regex)) ?? []
    results.value = items.map((r) => ({
      ...r,
      manualSeason:
        r.status === 'ok'
          ? String(r.season)
          : r.original_name.toUpperCase().includes('OVA')
            ? '0'
            : String(r.season ?? 1),
      manualEpisode: r.episode ?? '',
    }))
    recomputeConflicts()
  } catch (err) {
    toast.error('预览重命名失败', errorMessage(err))
  } finally {
    previewLoading.value = false
  }
}

function applyManual(item: EditableDryRunItem) {
  const sRaw = String(item.manualSeason ?? '').trim()
  const sUpper = sRaw.toUpperCase()
  const epRaw = String(item.manualEpisode ?? '').trim()

  if (!sRaw) {
    toast.warning('请至少填写目标季数或目录（如 1, 0, SP, Scans）')
    return
  }

  let s = Number.parseInt(sRaw, 10)
  let seasonStr = ''
  let seasonFolder = ''

  if (Number.isNaN(s) || !/^-?\d+$/.test(sRaw)) {
    if (sUpper === 'SP' || sUpper === 'OVA' || sUpper === 'SPECIALS') {
      s = 0
      seasonStr = '00'
      seasonFolder = 'Specials'
    } else {
      s = 0
      seasonStr = '00'
      seasonFolder = sRaw
    }
  } else {
    seasonStr = String(s).padStart(2, '0')
    seasonFolder = s === 0 ? 'Specials' : `Season ${s}`
  }

  item.season = s
  if (!epRaw) {
    item.episode = ''
    item.new_name = item.original_name
  } else {
    let epStr = epRaw
    if (!epRaw.includes('.')) {
      epStr = epRaw.padStart(2, '0')
    } else if (epRaw.startsWith('.')) {
      epStr = `0${epRaw}`
    } else if (epRaw.length === 3 && epRaw.indexOf('.') === 1) {
      epStr = `0${epRaw}`
    }
    item.episode = epStr
    item.new_name = `S${seasonStr}E${epStr}${item.ext}`
  }

  const baseTgt = item.target_dir.replace(/\\/g, '/').replace(/\/$/, '')
  item.target_path = `${baseTgt}/${seasonFolder}/${item.new_name}`
  item.status = 'ok'
  recomputeConflicts()
  toast.success('已应用局部修正，请检查全表后正式执行')
}

function quickToSP(item: EditableDryRunItem) {
  item.manualSeason = 'SP'
  applyManual(item)
}

function deleteSingleFile(item: EditableDryRunItem) {
  openConfirm(
    '删除源文件',
    `确认物理删除源文件「${item.original_name}」吗？此操作不可逆。`,
    '永久删除',
    async () => {
      try {
        await api.deleteLibraryFile(item.full_path)
        results.value = results.value.filter((r) => r.full_path !== item.full_path)
        selectedToDelete.value = selectedToDelete.value.filter((p) => p !== item.full_path)
        recomputeConflicts()
        toast.success('文件已永久删除')
      } catch (err) {
        toast.error('删除失败', errorMessage(err))
      }
    },
  )
}

function deleteSelectedFiles() {
  if (selectedToDelete.value.length === 0) return
  openConfirm(
    '批量删除源文件',
    `确认物理删除选中的 ${selectedToDelete.value.length} 个源文件吗？此操作不可逆。`,
    '永久删除',
    async () => {
      previewLoading.value = true
      try {
        const targets = [...selectedToDelete.value]
        const deleted = new Set<string>()
        for (const filePath of targets) {
          await api.deleteLibraryFile(filePath)
          deleted.add(filePath)
        }
        results.value = results.value.filter((r) => !deleted.has(r.full_path))
        selectedToDelete.value = []
        recomputeConflicts()
        toast.success(`已删除 ${deleted.size} 个文件`)
      } catch (err) {
        toast.error('部分文件删除失败', errorMessage(err))
      } finally {
        previewLoading.value = false
      }
    },
  )
}

async function applyRename() {
  const payload = results.value.map((item) => ({
    full_path: item.full_path,
    target_path: item.target_path,
  }))
  if (payload.length === 0) return
  previewProcessing.value = true
  try {
    const res = await api.libraryRename(payload)
    toast.success(`整理完成，成功移入 ${res.renamed} 个文件`)
    previewOpen.value = false
    await loadLibrary()
  } catch (err) {
    toast.error('执行整理失败', errorMessage(err))
  } finally {
    previewProcessing.value = false
  }
}

onMounted(() => {
  void loadLibrary()
})
</script>

<template>
  <div class="grid gap-6">
    <MoePageHeading title="本地媒体库" />

    <MoeCard padding="md">
      <form class="flex flex-wrap items-end gap-3" @submit.prevent="loadLibrary">
        <div class="min-w-[260px] flex-1">
          <MoeInput
            v-model="customPath"
            label="媒体库目录路径"
            placeholder="留空默认读取配置项中的 local_media_path"
          />
        </div>
        <MoeButton type="submit" color="primary" :loading="loading">
          <ScanSearch class="size-4" />
          扫描此路径
        </MoeButton>
      </form>
    </MoeCard>

    <div v-if="folders.length > 0" class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
      <MoeCard v-for="folder in folders" :key="folder.path" padding="md">
        <div class="flex h-full flex-col gap-3">
          <div class="flex items-center gap-3">
            <Folder class="size-8 shrink-0 text-warning" />
            <div class="min-w-0 flex-1">
              <div class="truncate text-sm font-semibold" :title="folder.name">
                {{ folder.name }}
              </div>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <MoeBadge v-if="folder.is_compliant && !folder.needs_rename" color="success">
              <CheckCircle2 class="mr-1 size-3.5" />
              已合规
            </MoeBadge>
            <MoeBadge v-if="folder.needs_rename" color="danger">
              <AlertCircle class="mr-1 size-3.5" />
              需修整散落剧集
            </MoeBadge>
            <MoeBadge v-if="!folder.is_compliant && !folder.needs_rename" color="default">
              暂无已识别结构
            </MoeBadge>
          </div>

          <div class="mt-auto flex justify-end pt-1">
            <MoeButton size="sm" variant="flat" color="primary" @click="openPreview(folder)">
              <Sparkles class="size-4" />
              重组为 Jellyfin 规范
            </MoeButton>
          </div>
        </div>
      </MoeCard>
    </div>

    <MoeCard v-else-if="!loading && scanned" padding="md">
      <MoeEmptyState
        title="媒体库目录中没有找到对应的番剧文件夹"
        description="请确认路径是否正确，或该目录下包含非隐藏的番剧子目录。"
        icon="layers"
      />
    </MoeCard>

    <MoeDialog
      v-model:open="previewOpen"
      title="重命名集数抓取预览"
      :description="targetFolder ? targetFolder.path : undefined"
      close-label="关闭"
      :show-close-action="false"
      size="lg"
    >
      <div class="grid gap-4">
        <MoeAlert
          v-if="targetFolder?.is_compliant"
          title="检测到该目录疑似已完成 Jellyfin 规范化"
          color="warning"
        >
          该目录下已存在 Season 或 Specials 等标准层级目录。继续执行将把子目录内搜寻到的文件重新归类和移动。
        </MoeAlert>

        <div class="flex flex-wrap items-end gap-3">
          <div class="min-w-[260px] flex-1">
            <MoeInput
              v-model="previewRegex"
              label="修正正则表达式（留空或 auto 为系统默认）"
              placeholder="例如: .*?(\d{2})\[GB\]"
            />
          </div>
          <MoeButton
            color="primary"
            :loading="previewLoading"
            @click="runPreview"
          >
            重新扫描解析
          </MoeButton>
          <MoeButton
            variant="bordered"
            color="danger"
            :disabled="selectedToDelete.length === 0 || previewLoading"
            @click="deleteSelectedFiles"
          >
            <Trash2 class="size-4" />
            删除选中源文件 ({{ selectedToDelete.length }})
          </MoeButton>
        </div>

        <details class="rounded-lg border border-line px-3 py-2 text-xs text-muted">
          <summary class="cursor-pointer font-medium text-primary">
            正则使用说明与常见例子
          </summary>
          <div class="mt-2 grid gap-1.5 leading-5">
            <p>系统会提取正则表达式中第一个括号 <code>()</code>（捕获组）匹配到的数字作为集数。</p>
            <p>• 纯数字开头带下划线（<code>10_burn-in.mp4</code>）：<code>^(\d{1,3})_</code></p>
            <p>• 特定组名和前后缀（<code>KxIX 01 [GB]</code>）：<code>KxIX\s+(\d{1,3})\s+\[GB\]</code></p>
            <p>• 下划线或前缀后跟集数（<code>ep10_v2.mp4</code>）：<code>ep(\d{1,3})_</code></p>
            <p>• 无数字的 OVA 或特别篇可在表格右侧使用「快捷 SP」或手动填写目录名。</p>
          </div>
        </details>

        <div class="max-h-[55vh] overflow-auto rounded-lg border border-line">
          <table class="w-full border-collapse text-left text-xs">
            <thead class="sticky top-0 z-10 border-b border-line bg-surface-raised">
              <tr>
                <th class="w-10 px-3 py-2.5">
                  <MoeCheckbox
                    label="全选"
                    hide-label
                    color="danger"
                    :model-value="allSelected"
                    @update:model-value="toggleAllSelect"
                  />
                </th>
                <th class="min-w-[240px] px-3 py-2.5 font-medium">原始文件名 (源路径)</th>
                <th class="min-w-[180px] px-3 py-2.5 font-medium">预计执行动作 (目标路径)</th>
                <th class="min-w-[300px] px-3 py-2.5 font-medium">手动修正操作区域</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-line">
              <tr
                v-for="item in results"
                :key="item.full_path"
                :class="item.conflict ? 'bg-danger/10' : ''"
              >
                <td class="px-3 py-2.5 align-top">
                  <MoeCheckbox
                    :label="`选择 ${item.original_name}`"
                    hide-label
                    color="danger"
                    :model-value="isRowSelected(item.full_path)"
                    @update:model-value="(val) => toggleRowSelect(item.full_path, val)"
                  />
                </td>
                <td class="px-3 py-2.5 align-top">
                  <div v-if="item.relative_path" class="mb-1 flex items-center gap-1 text-muted">
                    <FolderOpen class="size-3.5 shrink-0" />
                    <span class="truncate">{{ item.relative_path }}</span>
                  </div>
                  <div class="break-all font-medium autobgm-mono">{{ item.original_name }}</div>
                  <MoeBadge v-if="item.conflict" color="danger" class="mt-1">
                    发现重名冲突 (v1/v2?)
                  </MoeBadge>
                </td>
                <td class="px-3 py-2.5 align-top">
                  <template v-if="item.status === 'ok'">
                    <div class="break-all font-semibold text-success autobgm-mono">
                      {{ item.new_name }}
                    </div>
                    <div class="mt-0.5 text-muted">
                      移动至: <strong class="text-foreground">{{ targetFolderLabel(item) }}</strong>
                    </div>
                  </template>
                  <span v-else class="font-semibold text-danger">解析失败</span>
                </td>
                <td class="px-3 py-2.5 align-top">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <input
                      v-model="item.manualSeason"
                      type="text"
                      placeholder="1, SP..."
                      aria-label="季/目录"
                      class="moe-focus h-8 w-20 rounded-md border border-line bg-surface px-2 text-xs"
                    />
                    <input
                      v-model="item.manualEpisode"
                      type="text"
                      placeholder="集号(可选)"
                      aria-label="集号(可选)"
                      class="moe-focus h-8 w-24 rounded-md border border-line bg-surface px-2 text-xs"
                    />
                    <MoeButton size="sm" variant="flat" color="primary" @click="applyManual(item)">
                      应用修正
                    </MoeButton>
                    <MoeButton size="sm" variant="flat" color="warning" @click="quickToSP(item)">
                      快捷 SP
                    </MoeButton>
                    <MoeButton
                      size="sm"
                      icon-only
                      variant="light"
                      color="danger"
                      aria-label="删除源文件"
                      @click="deleteSingleFile(item)"
                    >
                      <Trash2 class="size-4" />
                    </MoeButton>
                  </div>
                </td>
              </tr>
              <tr v-if="results.length === 0 && !previewLoading">
                <td colspan="4" class="px-3 py-8 text-center text-muted">
                  该目录下未扫描到需要整理的文件
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <MoeButton
            variant="light"
            color="default"
            :disabled="previewProcessing"
            @click="previewOpen = false"
          >
            取消操作
          </MoeButton>
          <MoeButton
            color="danger"
            :loading="previewProcessing"
            :disabled="previewLoading || results.length === 0 || hasInvalidItems"
            @click="applyRename"
          >
            正式执行整理与剪切应用
          </MoeButton>
        </div>
      </template>
    </MoeDialog>

    <MoeAlertDialog
      v-model:open="confirmOpen"
      :title="confirmTitle"
      :description="confirmDesc"
      :confirm-label="confirmLabel"
      :pending="confirmPending"
      :close-on-confirm="false"
      @confirm="runConfirm"
    />
  </div>
</template>
