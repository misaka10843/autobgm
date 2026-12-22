<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import {
  MoeBadge,
  MoeButton,
  MoeCard,
  MoeDialog,
  MoeEmptyState,
  MoeInput,
  MoeNumberInput,
  MoePageHeading,
  MoeSelect,
  MoeSwitch,
  type MoeOption,
} from '@moetopia/ui'
import { Plus, Search, Pencil, Trash2, RefreshCw, ExternalLink } from '@lucide/vue'
import { api } from '../api'
import { useToast } from '../composables/useToast'
import type { BangumiSubject, EpisodeType, MikanSearchItem, Subscription, SubscriptionPayload } from '../types'
import { errorMessage } from '../utils/format'

const toast = useToast()

const loading = ref(true)
const subscriptions = ref<Subscription[]>([])
const togglingId = ref<number | null>(null)
const deletingId = ref<number | null>(null)

// Mikan search dialog
const mikanDialogOpen = ref(false)
const mikanQuery = ref('')
const mikanSearching = ref(false)
const mikanResults = ref<MikanSearchItem[]>([])
const subscribingUrl = ref<string | null>(null)

// Manual / Edit dialog
const editDialogOpen = ref(false)
const editingId = ref<number | null>(null)
const saving = ref(false)

const form = reactive<{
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
  episode_type: EpisodeType
  poster_url: string
  enabled: boolean
}>({
  title: '',
  year: '',
  season: 1,
  bangumi_id: 0,
  mikan_id: '',
  rss_url: '',
  subgroup: '',
  filter_regex: '',
  exclude_regex: '',
  rename_regex: '',
  episode_offset: 0,
  season_offset: 0,
  episode_type: 'episode',
  poster_url: '',
  enabled: true,
})

// Bangumi search helper inside edit dialog
const bgmSearching = ref(false)
const bgmResults = ref<BangumiSubject[]>([])

const episodeTypeOptions: MoeOption[] = [
  { value: 'episode', label: 'TV 剧集 (episode)' },
  { value: 'movie', label: '剧场版 (movie)' },
]

function resetForm() {
  editingId.value = null
  form.title = ''
  form.year = ''
  form.season = 1
  form.bangumi_id = 0
  form.mikan_id = ''
  form.rss_url = ''
  form.subgroup = ''
  form.filter_regex = ''
  form.exclude_regex = ''
  form.rename_regex = ''
  form.episode_offset = 0
  form.season_offset = 0
  form.episode_type = 'episode'
  form.poster_url = ''
  form.enabled = true
  bgmResults.value = []
}

async function loadSubscriptions() {
  loading.value = true
  try {
    subscriptions.value = (await api.listSubscriptions()) ?? []
  } catch (err) {
    toast.error('加载订阅列表失败', errorMessage(err))
  } finally {
    loading.value = false
  }
}

function openCreateDialog() {
  resetForm()
  editDialogOpen.value = true
}

function openEditDialog(sub: Subscription) {
  editingId.value = sub.id
  form.title = sub.title
  form.year = sub.year || ''
  form.season = sub.season || 1
  form.bangumi_id = sub.bangumi_id || 0
  form.mikan_id = sub.mikan_id || ''
  form.rss_url = sub.rss_url
  form.subgroup = sub.subgroup || ''
  form.filter_regex = sub.filter_regex || ''
  form.exclude_regex = sub.exclude_regex || ''
  form.rename_regex = sub.rename_regex || ''
  form.episode_offset = sub.episode_offset || 0
  form.season_offset = sub.season_offset || 0
  form.episode_type = sub.episode_type || 'episode'
  form.poster_url = sub.poster_url || ''
  form.enabled = sub.enabled
  bgmResults.value = []
  editDialogOpen.value = true
}

async function saveSubscription() {
  if (!form.title.trim()) {
    toast.warning('请填写番剧标题')
    return
  }
  if (!form.rss_url.trim()) {
    toast.warning('请填写 RSS 地址')
    return
  }

  saving.value = true
  const payload: SubscriptionPayload = {
    title: form.title.trim(),
    year: form.year.trim(),
    season: Number(form.season) || 1,
    bangumi_id: Number(form.bangumi_id) || 0,
    mikan_id: form.mikan_id.trim(),
    rss_url: form.rss_url.trim(),
    subgroup: form.subgroup.trim(),
    filter_regex: form.filter_regex.trim(),
    exclude_regex: form.exclude_regex.trim(),
    rename_regex: form.rename_regex.trim(),
    episode_offset: Number(form.episode_offset) || 0,
    season_offset: Number(form.season_offset) || 0,
    episode_type: form.episode_type,
    poster_url: form.poster_url.trim(),
    enabled: form.enabled,
  }

  try {
    if (editingId.value !== null) {
      await api.updateSubscription(editingId.value, payload)
      toast.success('订阅已更新')
    } else {
      await api.createSubscription(payload)
      toast.success('订阅已添加')
    }
    editDialogOpen.value = false
    await loadSubscriptions()
  } catch (err) {
    toast.error('保存订阅失败', errorMessage(err))
  } finally {
    saving.value = false
  }
}

async function toggleEnabled(sub: Subscription, enabled: boolean) {
  togglingId.value = sub.id
  const prev = sub.enabled
  sub.enabled = enabled
  try {
    const payload: SubscriptionPayload = {
      title: sub.title,
      year: sub.year,
      season: sub.season,
      bangumi_id: sub.bangumi_id,
      mikan_id: sub.mikan_id,
      rss_url: sub.rss_url,
      subgroup: sub.subgroup,
      filter_regex: sub.filter_regex,
      exclude_regex: sub.exclude_regex,
      rename_regex: sub.rename_regex,
      episode_offset: sub.episode_offset,
      season_offset: sub.season_offset,
      episode_type: sub.episode_type,
      poster_url: sub.poster_url,
      enabled,
    }
    await api.updateSubscription(sub.id, payload)
    toast.success(enabled ? `已启用「${sub.title}」` : `已暂停「${sub.title}」`)
  } catch (err) {
    sub.enabled = prev
    toast.error('更新状态失败', errorMessage(err))
  } finally {
    togglingId.value = null
  }
}

async function deleteSub(sub: Subscription) {
  if (!window.confirm(`确定删除订阅「${sub.title}」吗？`)) return
  deletingId.value = sub.id
  try {
    await api.deleteSubscription(sub.id)
    toast.success(`已删除「${sub.title}」`)
    await loadSubscriptions()
  } catch (err) {
    toast.error('删除订阅失败', errorMessage(err))
  } finally {
    deletingId.value = null
  }
}

async function runMikanSearch() {
  const q = mikanQuery.value.trim()
  if (!q) return
  mikanSearching.value = true
  try {
    mikanResults.value = (await api.searchMikan(q)) ?? []
    if (mikanResults.value.length === 0) {
      toast.info('未在 Mikan 找到匹配的番剧')
    }
  } catch (err) {
    toast.error('搜索 Mikan 失败', errorMessage(err))
  } finally {
    mikanSearching.value = false
  }
}

async function subscribeMikanItem(item: MikanSearchItem) {
  subscribingUrl.value = item.rss_url
  try {
    await api.createSubscription({
      title: item.title,
      year: '',
      season: 1,
      bangumi_id: item.bangumi_id || 0,
      mikan_id: item.mikan_id || '',
      rss_url: item.rss_url,
      subgroup: item.subgroup || '',
      filter_regex: '',
      exclude_regex: '',
      rename_regex: '',
      episode_offset: 0,
      season_offset: 0,
      episode_type: 'episode',
      poster_url: item.cover || '',
      enabled: true,
    })
    toast.success(`已订阅「${item.title}」`, item.subgroup ? `字幕组：${item.subgroup}` : undefined)
    await loadSubscriptions()
  } catch (err) {
    toast.error('订阅失败', errorMessage(err))
  } finally {
    subscribingUrl.value = null
  }
}

async function searchBangumiHelper() {
  const q = form.title.trim()
  if (!q) {
    toast.warning('请先填写番剧标题以搜索 Bangumi ID')
    return
  }
  bgmSearching.value = true
  try {
    bgmResults.value = (await api.searchBangumi(q)) ?? []
    if (bgmResults.value.length === 0) {
      toast.info('未找到匹配的 Bangumi 条目')
    }
  } catch (err) {
    toast.error('搜索 Bangumi 失败', errorMessage(err))
  } finally {
    bgmSearching.value = false
  }
}

function applyBangumiSubject(subject: BangumiSubject) {
  form.bangumi_id = subject.id
  if (subject.year && !form.year) {
    form.year = subject.year
  }
  if (subject.poster_url && !form.poster_url) {
    form.poster_url = subject.poster_url
  }
  bgmResults.value = []
  toast.success(`已关联 Bangumi ID: ${subject.id}`)
}

onMounted(loadSubscriptions)
</script>

<template>
  <div class="grid gap-6">
    <MoePageHeading
      title="追番订阅"
      description="管理 Mikan 与自定义 RSS 追番订阅，自动匹配 Bangumi ID 并推送至 qBittorrent。"
    >
      <template #actions>
        <MoeButton variant="bordered" color="default" :loading="loading" @click="loadSubscriptions">
          <RefreshCw class="size-4" />
          刷新
        </MoeButton>
        <MoeButton variant="flat" color="secondary" @click="mikanDialogOpen = true">
          <Search class="size-4" />
          搜索添加 (Mikan)
        </MoeButton>
        <MoeButton color="primary" @click="openCreateDialog">
          <Plus class="size-4" />
          手动添加
        </MoeButton>
      </template>
    </MoePageHeading>

    <MoeCard v-if="!loading && subscriptions.length === 0">
      <MoeEmptyState
        title="还没有任何追番订阅"
        description="点击「搜索添加 (Mikan)」快速搜索当季新番，或手动填写 RSS 订阅地址。"
      >
        <MoeButton color="primary" @click="mikanDialogOpen = true">
          <Search class="size-4" />
          从 Mikan 搜索添加
        </MoeButton>
        <MoeButton variant="bordered" color="default" @click="openCreateDialog">
          <Plus class="size-4" />
          手动添加
        </MoeButton>
      </MoeEmptyState>
    </MoeCard>

    <div v-else class="grid gap-4 md:grid-cols-2">
      <MoeCard v-for="sub in subscriptions" :key="sub.id" padding="md">
        <div class="flex gap-4">
          <img
            v-if="sub.poster_url"
            :src="sub.poster_url"
            :alt="sub.title"
            class="autobgm-poster"
            loading="lazy"
          />
          <div
            v-else
            class="autobgm-poster flex items-center justify-center text-xs font-semibold text-muted"
          >
            BGM
          </div>

          <div class="flex min-w-0 flex-1 flex-col justify-between gap-3">
            <div class="grid gap-1.5">
              <div class="flex items-start justify-between gap-2">
                <h3 class="truncate text-base font-semibold" :title="sub.title">{{ sub.title }}</h3>
                <MoeBadge v-if="sub.bangumi_id" color="primary" variant="flat">
                  BGM #{{ sub.bangumi_id }}
                </MoeBadge>
                <MoeBadge v-else color="warning" variant="flat">未关联 BGM</MoeBadge>
              </div>

              <div class="flex flex-wrap items-center gap-1.5 text-xs">
                <MoeBadge v-if="sub.year" color="default">{{ sub.year }}</MoeBadge>
                <MoeBadge color="secondary">
                  {{ sub.episode_type === 'movie' ? '剧场版' : `第 ${sub.season || 1} 季` }}
                </MoeBadge>
                <MoeBadge v-if="sub.subgroup" color="info">{{ sub.subgroup }}</MoeBadge>
                <MoeBadge v-if="sub.episode_offset" color="default">
                  集偏移 {{ sub.episode_offset > 0 ? `+${sub.episode_offset}` : sub.episode_offset }}
                </MoeBadge>
              </div>

              <p class="truncate text-xs text-muted autobgm-mono" :title="sub.rss_url">
                {{ sub.rss_url }}
              </p>
            </div>

            <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line pt-2.5">
              <MoeSwitch
                :model-value="sub.enabled"
                :label="sub.enabled ? '已启用' : '已暂停'"
                :disabled="togglingId === sub.id"
                @update:model-value="toggleEnabled(sub, $event)"
              />

              <div class="flex items-center gap-1.5">
                <MoeButton size="sm" variant="light" color="default" @click="openEditDialog(sub)">
                  <Pencil class="size-3.5" />
                  编辑
                </MoeButton>
                <MoeButton
                  size="sm"
                  variant="light"
                  color="danger"
                  :loading="deletingId === sub.id"
                  @click="deleteSub(sub)"
                >
                  <Trash2 class="size-3.5" />
                  删除
                </MoeButton>
              </div>
            </div>
          </div>
        </div>
      </MoeCard>
    </div>

    <!-- Mikan Search Dialog -->
    <MoeDialog
      v-model:open="mikanDialogOpen"
      title="从 Mikan 搜索番剧"
      description="输入番剧关键词搜索 Mikan 字幕组订阅源，点击「订阅」自动解析 Bangumi ID 并创建订阅。"
      close-label="关闭"
      :show-close-action="false"
      size="lg"
    >
      <form class="flex items-end gap-2" @submit.prevent="runMikanSearch">
        <div class="min-w-0 flex-1">
          <MoeInput
            v-model="mikanQuery"
            label="番剧名称"
            placeholder="例如：葬送的芙莉莲、胆大党..."
            type="search"
          />
        </div>
        <MoeButton type="submit" color="primary" :loading="mikanSearching">
          <Search class="size-4" />
          搜索
        </MoeButton>
      </form>

      <div v-if="mikanResults.length > 0" class="grid max-h-[55vh] gap-2.5 overflow-y-auto pr-1">
        <div
          v-for="item in mikanResults"
          :key="`${item.mikan_id}-${item.subgroup_id}-${item.rss_url}`"
          class="flex items-center gap-3 rounded-xl border border-line bg-surface p-3"
        >
          <img
            v-if="item.cover"
            :src="item.cover"
            :alt="item.title"
            class="autobgm-poster-sm"
            loading="lazy"
          />
          <div class="min-w-0 flex-1">
            <p class="truncate text-sm font-semibold" :title="item.title">{{ item.title }}</p>
            <div class="mt-1 flex flex-wrap items-center gap-1.5">
              <MoeBadge v-if="item.subgroup" color="info">{{ item.subgroup }}</MoeBadge>
              <MoeBadge v-if="item.bangumi_id" color="primary">BGM #{{ item.bangumi_id }}</MoeBadge>
            </div>
            <p class="mt-1 truncate text-xs text-muted autobgm-mono" :title="item.rss_url">
              {{ item.rss_url }}
            </p>
          </div>
          <MoeButton
            size="sm"
            color="primary"
            :loading="subscribingUrl === item.rss_url"
            @click="subscribeMikanItem(item)"
          >
            订阅
          </MoeButton>
        </div>
      </div>

      <MoeEmptyState
        v-else-if="!mikanSearching"
        title="输入关键词开始搜索"
        description="将直接查询配置的 Mikan 站点并列出可用字幕组 RSS。"
        icon="search"
      />

      <template #footer="{ close }">
        <div class="flex justify-end">
          <MoeButton variant="bordered" color="default" @click="close">关闭</MoeButton>
        </div>
      </template>
    </MoeDialog>

    <!-- Manual Add / Edit Subscription Dialog -->
    <MoeDialog
      v-model:open="editDialogOpen"
      :title="editingId !== null ? '编辑订阅' : '手动添加订阅'"
      description="配置 RSS 源、重命名与过滤正则、季数/集数偏移以及 Bangumi ID。"
      close-label="取消"
      :show-close-action="false"
      size="lg"
    >
      <form id="subscription-form" class="grid gap-4" @submit.prevent="saveSubscription">
        <div class="grid gap-4 sm:grid-cols-2">
          <MoeInput v-model="form.title" label="番剧标题 *" placeholder="用于 Jellyfin 目录命名" />
          <MoeInput v-model="form.year" label="年份" placeholder="例如：2025" />
        </div>

        <MoeInput
          v-model="form.rss_url"
          label="RSS 订阅地址 *"
          placeholder="https://mikanani.me/RSS/Bangumi?bangumiId=...&subgroupid=..."
        />

        <div class="grid gap-4 sm:grid-cols-3">
          <MoeNumberInput v-model="form.season" label="季数 (Season)" :min="0" :max="99" />
          <MoeSelect v-model="form.episode_type" label="条目类型" :options="episodeTypeOptions" />
          <MoeInput v-model="form.subgroup" label="字幕组" placeholder="例如：LoliHouse" />
        </div>

        <div class="grid gap-2 rounded-xl border border-line bg-surface-raised p-3">
          <div class="flex flex-wrap items-end gap-2">
            <div class="min-w-0 flex-1">
              <MoeNumberInput
                v-model="form.bangumi_id"
                label="Bangumi ID"
                :min="0"
                description="用于生成 tvshow.nfo 中的 <bangumiid>"
              />
            </div>
            <MoeButton
              type="button"
              variant="flat"
              color="secondary"
              :loading="bgmSearching"
              @click="searchBangumiHelper"
            >
              <Search class="size-4" />
              搜索 Bangumi ID
            </MoeButton>
            <a
              v-if="form.bangumi_id > 0"
              :href="`https://bgm.tv/subject/${form.bangumi_id}`"
              target="_blank"
              rel="noreferrer"
              class="inline-flex items-center gap-1 px-2 py-2 text-xs font-medium text-primary hover:underline"
            >
              打开 bgm.tv
              <ExternalLink class="size-3.5" />
            </a>
          </div>

          <div v-if="bgmResults.length > 0" class="grid max-h-48 gap-2 overflow-y-auto pt-2">
            <button
              v-for="item in bgmResults"
              :key="item.id"
              type="button"
              class="flex items-center gap-3 rounded-lg border border-line bg-surface p-2 text-left transition hover:border-primary"
              @click="applyBangumiSubject(item)"
            >
              <img
                v-if="item.poster_url"
                :src="item.poster_url"
                :alt="item.name_cn || item.name"
                class="h-12 w-9 rounded object-cover"
              />
              <div class="min-w-0 flex-1">
                <p class="truncate text-sm font-medium">{{ item.name_cn || item.name }}</p>
                <p class="truncate text-xs text-muted">
                  ID: {{ item.id }} · {{ item.date || item.year || '未知日期' }}
                </p>
              </div>
              <MoeBadge color="primary">选用</MoeBadge>
            </button>
          </div>
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <MoeInput
            v-model="form.filter_regex"
            label="包含正则 (Filter Regex)"
            placeholder="例如：1080p|CHS"
          />
          <MoeInput
            v-model="form.exclude_regex"
            label="排除正则 (Exclude Regex)"
            placeholder="例如：720p|合集|BIG5"
          />
        </div>

        <div class="grid gap-4 sm:grid-cols-3">
          <MoeInput
            v-model="form.rename_regex"
            label="自定义集数正则"
            placeholder="留空使用内置解析器"
          />
          <MoeNumberInput v-model="form.episode_offset" label="集数偏移" :min="-500" :max="500" />
          <MoeNumberInput v-model="form.season_offset" label="季数偏移" :min="-50" :max="50" />
        </div>

        <div class="flex items-center justify-between pt-1">
          <MoeSwitch v-model="form.enabled" label="启用此订阅" />
        </div>
      </form>

      <template #footer="{ close }">
        <div class="flex justify-end gap-2">
          <MoeButton variant="bordered" color="default" @click="close">取消</MoeButton>
          <MoeButton type="submit" form="subscription-form" color="primary" :loading="saving">
            保存订阅
          </MoeButton>
        </div>
      </template>
    </MoeDialog>
  </div>
</template>
