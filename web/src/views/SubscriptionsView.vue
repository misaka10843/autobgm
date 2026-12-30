<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import {
  MoeAlertDialog,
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
import {
  Plus,
  Search,
  Pencil,
  Trash2,
  RefreshCw,
  ExternalLink,
  FolderSearch,
  RotateCcw,
  Sparkles,
} from '@lucide/vue'
import { api } from '../api'
import EpisodeProgressBar from '../components/EpisodeProgressBar.vue'
import SiteButton from '../components/SiteButton.vue'
import { useToast } from '../composables/useToast'
import type {
  AniBTAnimeGroups,
  AniBTGroupInfo,
  AniBTSearchItem,
  BangumiSubject,
  EpisodeType,
  LocalEpisodeScan,
  MikanSearchItem,
  RSSPreviewItem,
  Subscription,
  SubscriptionPayload,
} from '../types'
import { errorMessage, formatTime } from '../utils/format'

const props = defineProps<{
  initialMikanQuery?: string
  initialAnibtBgmId?: number
}>()

const emit = defineEmits<{
  consumedMikanQuery: []
  consumedAnibtBgmId: []
}>()

const toast = useToast()

const WEEKDAY_LABELS = ['周一', '周二', '周三', '周四', '周五', '周六', '周日']

const loading = ref(true)
const subscriptions = ref<Subscription[]>([])
const deletedSubscriptions = ref<Subscription[]>([])
const trashView = ref(false)
const togglingId = ref<number | null>(null)
const deletingId = ref<number | null>(null)
const restoringId = ref<number | null>(null)

const confirmOpen = ref(false)
const confirmPending = ref(false)
const confirmTitle = ref('')
const confirmDesc = ref('')
const confirmLabel = ref('确认')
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

// Mikan search dialog
const mikanDialogOpen = ref(false)
const mikanQuery = ref('')
const mikanSearching = ref(false)
const mikanResults = ref<MikanSearchItem[]>([])

// AniBT search & subgroup dialog
const anibtDialogOpen = ref(false)
const anibtQuery = ref('')
const anibtSearching = ref(false)
const anibtResults = ref<AniBTSearchItem[]>([])
const anibtLoadingGroups = ref(false)
const anibtSelectedAnime = ref<AniBTSearchItem | null>(null)
const anibtGroups = ref<AniBTAnimeGroups | null>(null)
const anibtResolution = ref('')
const anibtFormat = ref('')

const anibtResolutionOptions: MoeOption[] = [
  { value: '', label: '全部分辨率' },
  { value: '2160p', label: '2160p' },
  { value: '1080p', label: '1080p' },
  { value: '720p', label: '720p' },
]

const anibtFormatOptions: MoeOption[] = [
  { value: '', label: '全部格式' },
  { value: 'MKV', label: 'MKV' },
  { value: 'MP4', label: 'MP4' },
]

// Manual / Edit dialog
const editDialogOpen = ref(false)
const editingId = ref<number | null>(null)
const saving = ref(false)
const resolving = ref(false)
const scanningLocal = ref(false)
const loadingPreview = ref(false)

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
  start_episode: number
  total_episodes: number
  skip_existing: boolean
  air_weekday: number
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
  start_episode: 0,
  total_episodes: 0,
  skip_existing: true,
  air_weekday: -1,
  episode_type: 'episode',
  poster_url: '',
  enabled: true,
})

const airWeekdayString = computed({
  get: () => String(form.air_weekday),
  set: (val: string) => {
    const parsed = Number(val)
    form.air_weekday = Number.isNaN(parsed) ? -1 : parsed
  },
})

const weekdayOptions: MoeOption[] = [
  { value: '-1', label: '未知' },
  { value: '0', label: '周一' },
  { value: '1', label: '周二' },
  { value: '2', label: '周三' },
  { value: '3', label: '周四' },
  { value: '4', label: '周五' },
  { value: '5', label: '周六' },
  { value: '6', label: '周日' },
]

// Bangumi search helper inside edit dialog
const bgmSearching = ref(false)
const bgmResults = ref<BangumiSubject[]>([])

// Live RSS preview & local scan state inside edit dialog
const rssPreviewItems = ref<RSSPreviewItem[]>([])
const rssPreviewError = ref('')
const localScan = ref<LocalEpisodeScan | null>(null)

const episodeTypeOptions: MoeOption[] = [
  { value: 'episode', label: 'TV 剧集 (episode)' },
  { value: 'movie', label: '剧场版 (movie)' },
]

const filterRegexResult = computed(() => {
  const raw = form.filter_regex.trim()
  if (!raw) return { re: null as RegExp | null, error: '' }
  try {
    return { re: new RegExp(raw, 'i'), error: '' }
  } catch (err) {
    return { re: null, error: errorMessage(err) }
  }
})

const excludeRegexResult = computed(() => {
  const raw = form.exclude_regex.trim()
  if (!raw) return { re: null as RegExp | null, error: '' }
  try {
    return { re: new RegExp(raw, 'i'), error: '' }
  } catch (err) {
    return { re: null, error: errorMessage(err) }
  }
})

type PreviewStatus =
  | 'matched'
  | 'excluded'
  | 'filtered'
  | 'skipped_collection'
  | 'skipped_start'
  | 'skipped_local'

interface EvaluatedPreviewItem extends RSSPreviewItem {
  status: PreviewStatus
  effectiveEp: number
}

const evaluatedPreview = computed<EvaluatedPreviewItem[]>(() => {
  const inc = filterRegexResult.value.re
  const exc = excludeRegexResult.value.re
  const localSet = new Set<number>(localScan.value?.episodes ?? [])
  const offset = Number(form.episode_offset) || 0
  const startEp = Number(form.start_episode) || 0

  return rssPreviewItems.value.map((item) => {
    const effectiveEp = item.episode_num >= 0 ? item.episode_num + offset : -1
    const isRevisionUpgrade = (item.revision || 1) > 1
    let status: PreviewStatus = 'matched'

    if (item.is_collection) {
      status = 'skipped_collection'
    } else if (inc && !inc.test(item.title)) {
      status = 'filtered'
    } else if (exc && exc.test(item.title)) {
      status = 'excluded'
    } else if (effectiveEp >= 0 && !isRevisionUpgrade && startEp > 0 && effectiveEp <= startEp) {
      status = 'skipped_start'
    } else if (effectiveEp >= 0 && !isRevisionUpgrade && form.skip_existing && localSet.has(effectiveEp)) {
      status = 'skipped_local'
    }

    return { ...item, status, effectiveEp }
  })
})

const matchedCount = computed(
  () => evaluatedPreview.value.filter((item) => item.status === 'matched').length,
)

function previewBadgeColor(status: PreviewStatus) {
  switch (status) {
    case 'matched':
      return 'success'
    case 'excluded':
      return 'danger'
    case 'skipped_start':
    case 'skipped_local':
      return 'info'
    default:
      return 'default'
  }
}

function previewStatusLabel(status: PreviewStatus) {
  switch (status) {
    case 'matched':
      return '将下载'
    case 'excluded':
      return '排除正则'
    case 'filtered':
      return '未匹配包含'
    case 'skipped_collection':
      return '合集跳过'
    case 'skipped_start':
      return '<=已下载'
    case 'skipped_local':
      return '本地已有'
  }
}

function weekdayLabel(wd: number) {
  return wd >= 0 && wd <= 6 ? WEEKDAY_LABELS[wd] : ''
}

function buildPayload(enabledOverride?: boolean): SubscriptionPayload {
  return {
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
    start_episode: Number(form.start_episode) || 0,
    total_episodes: Number(form.total_episodes) || 0,
    skip_existing: form.skip_existing,
    air_weekday: form.air_weekday,
    episode_type: form.episode_type,
    poster_url: form.poster_url.trim(),
    enabled: enabledOverride ?? form.enabled,
  }
}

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
  form.start_episode = 0
  form.total_episodes = 0
  form.skip_existing = true
  form.air_weekday = -1
  form.episode_type = 'episode'
  form.poster_url = ''
  form.enabled = true
  bgmResults.value = []
  rssPreviewItems.value = []
  rssPreviewError.value = ''
  localScan.value = null
}

async function loadSubscriptions() {
  loading.value = true
  try {
    const [active, deleted] = await Promise.all([
      api.listSubscriptions(),
      api.listDeletedSubscriptions(),
    ])
    subscriptions.value = active ?? []
    deletedSubscriptions.value = deleted ?? []
  } catch (err) {
    toast.error('加载订阅列表失败', errorMessage(err))
  } finally {
    loading.value = false
  }
}

async function resolveMetadata(silent = false) {
  if (!form.rss_url.trim() && !form.title.trim() && form.bangumi_id <= 0) {
    if (!silent) toast.warning('请先填写标题、RSS 地址或 Bangumi ID')
    return
  }
  resolving.value = true
  try {
    const resolved = await api.resolveSubscription(buildPayload())
    if (resolved.title && !form.title) form.title = resolved.title
    if (resolved.year) form.year = resolved.year
    if (resolved.bangumi_id > 0) form.bangumi_id = resolved.bangumi_id
    if (resolved.mikan_id && !form.mikan_id) form.mikan_id = resolved.mikan_id
    if (resolved.poster_url && !form.poster_url) form.poster_url = resolved.poster_url
    if (resolved.air_weekday >= 0) form.air_weekday = resolved.air_weekday
    if (resolved.total_episodes > 0 && !form.total_episodes) {
      form.total_episodes = resolved.total_episodes
    }
    if (!silent) {
      toast.success(
        '元数据已更新',
        resolved.year ? `年份：${resolved.year}` : undefined,
      )
    }
    await scanLocal()
  } catch (err) {
    if (!silent) toast.error('获取元数据失败', errorMessage(err))
  } finally {
    resolving.value = false
  }
}

async function loadRSSPreview() {
  const url = form.rss_url.trim()
  if (!url) {
    rssPreviewItems.value = []
    rssPreviewError.value = ''
    return
  }
  loadingPreview.value = true
  rssPreviewError.value = ''
  try {
    rssPreviewItems.value = (await api.previewRSS(url, form.rename_regex.trim())) ?? []
  } catch (err) {
    rssPreviewItems.value = []
    rssPreviewError.value = errorMessage(err)
  } finally {
    loadingPreview.value = false
  }
}

async function scanLocal() {
  if (!form.title.trim()) {
    localScan.value = null
    return
  }
  scanningLocal.value = true
  try {
    localScan.value = await api.scanLocalEpisodes({
      title: form.title.trim(),
      year: form.year.trim(),
      season: Number(form.season) || 1,
      season_offset: Number(form.season_offset) || 0,
      episode_type: form.episode_type,
      rename_regex: form.rename_regex.trim(),
    })
  } catch (err) {
    toast.error('扫描本地目录失败', errorMessage(err))
  } finally {
    scanningLocal.value = false
  }
}

function openCreateDialog() {
  resetForm()
  editDialogOpen.value = true
}

function openEditDialog(sub: Subscription) {
  resetForm()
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
  form.start_episode = sub.start_episode || 0
  form.total_episodes = sub.total_episodes || 0
  form.skip_existing = sub.skip_existing ?? true
  form.air_weekday = typeof sub.air_weekday === 'number' ? sub.air_weekday : -1
  form.episode_type = sub.episode_type || 'episode'
  form.poster_url = sub.poster_url || ''
  form.enabled = sub.enabled
  editDialogOpen.value = true
  void loadRSSPreview()
  void scanLocal()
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
  if (filterRegexResult.value.error || excludeRegexResult.value.error) {
    toast.warning('正则语法有误，请修正后再保存')
    return
  }

  saving.value = true
  const payload = buildPayload()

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
      start_episode: sub.start_episode || 0,
      total_episodes: sub.total_episodes || 0,
      skip_existing: sub.skip_existing ?? true,
      air_weekday: typeof sub.air_weekday === 'number' ? sub.air_weekday : -1,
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

function deleteSub(sub: Subscription) {
  openConfirm(
    '移入回收站',
    `确定将订阅「${sub.title}」移入回收站吗？移入后可在回收站恢复或彻底删除。`,
    '移入回收站',
    async () => {
      deletingId.value = sub.id
      try {
        await api.deleteSubscription(sub.id, false)
        toast.success(`已移入回收站「${sub.title}」`, '可在回收站中恢复或彻底删除')
        await loadSubscriptions()
      } catch (err) {
        toast.error('移入回收站失败', errorMessage(err))
      } finally {
        deletingId.value = null
      }
    },
  )
}

async function restoreSub(sub: Subscription) {
  restoringId.value = sub.id
  try {
    await api.restoreSubscription(sub.id)
    toast.success(`已恢复订阅「${sub.title}」`)
    await loadSubscriptions()
  } catch (err) {
    toast.error('恢复订阅失败', errorMessage(err))
  } finally {
    restoringId.value = null
  }
}

function purgeSub(sub: Subscription) {
  openConfirm(
    '彻底删除订阅',
    `确定彻底删除「${sub.title}」吗？这将同步清除该订阅关联的种子记录、活动日志与通知，无法恢复。`,
    '彻底删除',
    async () => {
      deletingId.value = sub.id
      try {
        await api.deleteSubscription(sub.id, true)
        toast.success(`已彻底删除「${sub.title}」`)
        await loadSubscriptions()
      } catch (err) {
        toast.error('彻底删除失败', errorMessage(err))
      } finally {
        deletingId.value = null
      }
    },
  )
}

function emptyTrash() {
  if (deletedSubscriptions.value.length === 0) return
  openConfirm(
    '清空回收站',
    `确定清空回收站（共 ${deletedSubscriptions.value.length} 个订阅）吗？这将同步清除所有关联的种子记录、活动日志与通知，无法恢复。`,
    '确认清空',
    async () => {
      loading.value = true
      try {
        const res = await api.emptySubscriptionTrash()
        toast.success(`已清空回收站，彻底删除 ${res.deleted} 个订阅`)
        await loadSubscriptions()
      } catch (err) {
        toast.error('清空回收站失败', errorMessage(err))
      } finally {
        loading.value = false
      }
    },
  )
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

function subscribeMikanItem(item: MikanSearchItem) {
  mikanDialogOpen.value = false
  resetForm()
  form.title = item.title
  form.mikan_id = item.mikan_id || ''
  form.rss_url = item.rss_url
  form.subgroup = item.subgroup || ''
  form.bangumi_id = item.bangumi_id || 0
  form.poster_url = item.cover || ''
  form.year = item.year || ''
  form.total_episodes = item.total_episodes || 0
  form.skip_existing = true
  form.air_weekday = typeof item.air_weekday === 'number' ? item.air_weekday : -1
  editDialogOpen.value = true

  void resolveMetadata(true)
  void loadRSSPreview()
  void scanLocal()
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
  if (!form.title && (subject.name_cn || subject.name)) {
    form.title = subject.name_cn || subject.name
  }
  if (subject.year) {
    form.year = subject.year
  }
  if (typeof subject.air_weekday === 'number' && subject.air_weekday >= 0) {
    form.air_weekday = subject.air_weekday
  }
  if (subject.poster_url && !form.poster_url) {
    form.poster_url = subject.poster_url
  }
  if (subject.total_episodes && subject.total_episodes > 0 && !form.total_episodes) {
    form.total_episodes = subject.total_episodes
  }
  bgmResults.value = []
  toast.success(`已关联 Bangumi ID: ${subject.id}`)
  void scanLocal()
}

function openAnibtDialog() {
  anibtSelectedAnime.value = null
  anibtGroups.value = null
  anibtDialogOpen.value = true
}

async function runAnibtSearch() {
  const q = anibtQuery.value.trim()
  if (!q) return
  anibtSearching.value = true
  anibtSelectedAnime.value = null
  anibtGroups.value = null
  try {
    anibtResults.value = (await api.searchAniBT(q, 10)) ?? []
    if (anibtResults.value.length === 0) {
      toast.info('未在 AniBT 找到匹配的番剧')
    }
  } catch (err) {
    toast.error('搜索 AniBT 失败', errorMessage(err))
  } finally {
    anibtSearching.value = false
  }
}

async function selectAnibtAnime(item: AniBTSearchItem | number) {
  const bgmId = typeof item === 'number' ? item : item.bgm_id
  anibtSelectedAnime.value = typeof item === 'number' ? null : item
  anibtLoadingGroups.value = true
  anibtGroups.value = null
  try {
    anibtGroups.value = await api.getAniBTGroups(bgmId)
    if (anibtGroups.value.groups.length === 0) {
      toast.info('该番剧在 AniBT 暂无活跃字幕组')
    }
  } catch (err) {
    toast.error('获取 AniBT 字幕组失败', errorMessage(err))
  } finally {
    anibtLoadingGroups.value = false
  }
}

function subscribeAnibtGroup(group: AniBTGroupInfo) {
  const info = anibtGroups.value
  const anime = anibtSelectedAnime.value
  if (!info) return

  let rssUrl = group.rss_url
  const params = new URLSearchParams()
  if (anibtResolution.value) params.set('resolution', anibtResolution.value)
  if (anibtFormat.value) params.set('format', anibtFormat.value)
  const extra = params.toString()
  if (extra) {
    rssUrl += (rssUrl.includes('?') ? '&' : '?') + extra
  }

  anibtDialogOpen.value = false
  resetForm()
  form.title = info.title || anime?.name_cn || anime?.name || ''
  form.year = anime?.year || ''
  form.bangumi_id = info.bgm_id
  form.subgroup = group.name
  form.poster_url = anime?.image || ''
  form.episode_offset = info.suggested_episode_offset || 0
  form.rss_url = rssUrl
  form.skip_existing = true
  form.air_weekday = -1
  editDialogOpen.value = true

  void resolveMetadata(true)
  void loadRSSPreview()
  void scanLocal()
}

function handleIncomingMikanQuery(query?: string) {
  const q = query?.trim()
  if (!q) return
  mikanQuery.value = q
  mikanDialogOpen.value = true
  emit('consumedMikanQuery')
  void runMikanSearch()
}

function handleIncomingAnibtBgmId(bgmId?: number) {
  if (!bgmId || bgmId <= 0) return
  anibtDialogOpen.value = true
  anibtResults.value = []
  emit('consumedAnibtBgmId')
  void selectAnibtAnime(bgmId)
}

watch(
  () => props.initialMikanQuery,
  (val) => handleIncomingMikanQuery(val),
)

watch(
  () => props.initialAnibtBgmId,
  (val) => handleIncomingAnibtBgmId(val),
)

onMounted(() => {
  void loadSubscriptions()
  handleIncomingMikanQuery(props.initialMikanQuery)
  handleIncomingAnibtBgmId(props.initialAnibtBgmId)
})
</script>

<template>
  <div class="grid gap-6">
    <MoePageHeading :title="trashView ? '订阅回收站' : '追番订阅'">
      <template #actions>
        <template v-if="trashView">
          <MoeButton variant="bordered" color="default" @click="trashView = false">
            返回订阅列表
          </MoeButton>
          <MoeButton
            variant="flat"
            color="danger"
            :disabled="deletedSubscriptions.length === 0"
            :loading="loading"
            @click="emptyTrash"
          >
            <Trash2 class="size-4" />
            清空回收站
          </MoeButton>
        </template>
        <template v-else>
          <MoeButton variant="bordered" color="default" @click="trashView = true">
            <Trash2 class="size-4" />
            回收站 ({{ deletedSubscriptions.length }})
          </MoeButton>
          <MoeButton variant="bordered" color="default" :loading="loading" @click="loadSubscriptions">
            <RefreshCw class="size-4" />
            刷新
          </MoeButton>
          <SiteButton site="anibt" label="AniBT" @click="openAnibtDialog" />
          <SiteButton site="mikan" label="Mikan" @click="mikanDialogOpen = true" />
          <MoeButton color="primary" @click="openCreateDialog">
            <Plus class="size-4" />
            手动添加
          </MoeButton>
        </template>
      </template>
    </MoePageHeading>

    <template v-if="trashView">
      <MoeCard v-if="!loading && deletedSubscriptions.length === 0">
        <MoeEmptyState
          title="回收站为空"
          description="已删除的订阅会暂存在这里，支持恢复或彻底删除关联记录。"
          icon="inbox"
        />
      </MoeCard>

      <div v-else class="grid gap-4 md:grid-cols-2">
        <MoeCard v-for="sub in deletedSubscriptions" :key="sub.id" padding="md">
          <div class="flex gap-4">
            <img
              v-if="sub.poster_url"
              :src="sub.poster_url"
              :alt="sub.title"
              class="autobgm-poster opacity-75"
              loading="lazy"
            />
            <div
              v-else
              class="autobgm-poster flex items-center justify-center text-xs font-semibold text-muted opacity-75"
            >
              BGM
            </div>

            <div class="flex min-w-0 flex-1 flex-col justify-between gap-3">
              <div class="grid gap-1.5">
                <div class="flex items-start justify-between gap-2">
                  <h3 class="truncate text-base font-semibold" :title="sub.title">{{ sub.title }}</h3>
                  <MoeBadge color="default" variant="flat">已删除</MoeBadge>
                </div>
                <p v-if="sub.deleted_at" class="text-xs text-muted">
                  删除时间：{{ formatTime(sub.deleted_at) }}
                </p>
                <p class="truncate text-xs text-muted autobgm-mono" :title="sub.rss_url">
                  {{ sub.rss_url }}
                </p>
              </div>

              <div class="flex items-center justify-end gap-2 border-t border-line pt-2.5">
                <MoeButton
                  size="sm"
                  variant="flat"
                  color="primary"
                  :loading="restoringId === sub.id"
                  @click="restoreSub(sub)"
                >
                  <RotateCcw class="size-3.5" />
                  恢复
                </MoeButton>
                <MoeButton
                  size="sm"
                  variant="flat"
                  color="danger"
                  :loading="deletingId === sub.id"
                  @click="purgeSub(sub)"
                >
                  <Trash2 class="size-3.5" />
                  彻底删除
                </MoeButton>
              </div>
            </div>
          </div>
        </MoeCard>
      </div>
    </template>

    <MoeCard v-else-if="!loading && subscriptions.length === 0">
      <MoeEmptyState title="暂无订阅">
        <SiteButton site="anibt" label="AniBT" @click="openAnibtDialog" />
        <SiteButton site="mikan" label="Mikan" @click="mikanDialogOpen = true" />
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
            <div class="grid min-w-0 gap-1.5">
              <div class="flex min-w-0 items-start justify-between gap-2">
                <h3 class="min-w-0 truncate text-base font-semibold" :title="sub.title">{{ sub.title }}</h3>
                <MoeBadge
                  v-if="sub.bangumi_id"
                  color="primary"
                  variant="flat"
                  class="shrink-0 whitespace-nowrap"
                >
                  BGM #{{ sub.bangumi_id }}
                </MoeBadge>
                <MoeBadge v-else color="warning" variant="flat" class="shrink-0 whitespace-nowrap">
                  未关联 BGM
                </MoeBadge>
              </div>

              <div class="flex flex-wrap items-center gap-1.5 text-xs">
                <MoeBadge v-if="sub.year" color="default">{{ sub.year }}</MoeBadge>
                <MoeBadge v-if="weekdayLabel(sub.air_weekday)" color="info" variant="flat">
                  {{ weekdayLabel(sub.air_weekday) }}
                </MoeBadge>
                <MoeBadge color="secondary">
                  {{ sub.episode_type === 'movie' ? '剧场版' : `第 ${sub.season || 1} 季` }}
                </MoeBadge>
                <MoeBadge v-if="sub.subgroup" color="info">{{ sub.subgroup }}</MoeBadge>
                <MoeBadge v-if="sub.start_episode > 0" color="default" title="自动跳过小于等于该集数的旧资源">
                  跳过 ≤ E{{ sub.start_episode }}
                </MoeBadge>
                <MoeBadge v-if="sub.episode_offset" color="default">
                  集偏移 {{ sub.episode_offset > 0 ? `+${sub.episode_offset}` : sub.episode_offset }}
                </MoeBadge>
                <MoeBadge
                  v-if="sub.enabled && sub.stale_notified_at"
                  color="warning"
                  variant="flat"
                  :title="sub.last_item_at ? `最近更新: ${formatTime(sub.last_item_at)}` : '长时间未收到新条目'"
                >
                  疑似停更/完结
                </MoeBadge>
              </div>

              <EpisodeProgressBar
                v-if="sub.episode_type !== 'movie' && sub.progress"
                :progress="sub.progress"
              />

              <p v-if="sub.last_item_at" class="text-[11px] text-muted">
                最近更新：{{ formatTime(sub.last_item_at) }}
              </p>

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

    <!-- AniBT Search & Subgroup Dialog -->
    <MoeDialog
      v-model:open="anibtDialogOpen"
      title="AniBT 搜索"
      close-label="关闭"
      :show-close-action="false"
      size="lg"
    >
      <form class="flex items-end gap-2" @submit.prevent="runAnibtSearch">
        <div class="min-w-0 flex-1">
          <MoeInput
            v-model="anibtQuery"
            label="番剧名称或 Bangumi ID"
            placeholder="例如：药屋少女、568244..."
            type="search"
          />
        </div>
        <MoeButton type="submit" color="primary" :loading="anibtSearching">
          <Search class="size-4" />
          搜索
        </MoeButton>
      </form>

      <div v-if="anibtLoadingGroups" class="py-6 text-center text-sm text-muted">
        正在获取 AniBT 字幕组列表...
      </div>

      <div v-else-if="anibtGroups" class="grid gap-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-center gap-2">
            <h4 class="text-sm font-semibold">{{ anibtGroups.title }}</h4>
            <MoeBadge color="primary" variant="flat">BGM #{{ anibtGroups.bgm_id }}</MoeBadge>
            <MoeBadge v-if="anibtGroups.suggested_episode_offset !== 0" color="warning" variant="flat">
              检测到系列集数偏移: {{ anibtGroups.suggested_episode_offset }}
            </MoeBadge>
          </div>
          <MoeButton
            v-if="anibtResults.length > 0"
            size="sm"
            variant="light"
            color="default"
            @click="anibtGroups = null"
          >
            返回搜索结果
          </MoeButton>
        </div>

        <div class="grid gap-3 sm:grid-cols-2">
          <MoeSelect
            v-model="anibtResolution"
            label="服务端分辨率筛选"
            :options="anibtResolutionOptions"
          />
          <MoeSelect
            v-model="anibtFormat"
            label="服务端封装格式筛选"
            :options="anibtFormatOptions"
          />
        </div>

        <div v-if="anibtGroups.groups.length > 0" class="grid max-h-[45vh] gap-2 overflow-y-auto pr-1">
          <div
            v-for="group in anibtGroups.groups"
            :key="group.group_id || group.slug"
            class="flex items-center justify-between gap-3 rounded-xl border border-line bg-surface p-3"
          >
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5">
                <p class="truncate text-sm font-semibold">{{ group.name }}</p>
                <MoeBadge color="info" variant="flat">已发布 {{ group.published_episodes.length }} 集</MoeBadge>
                <MoeBadge color="default" variant="flat">共 {{ group.total_releases }} 条</MoeBadge>
              </div>
              <p class="mt-1 truncate text-xs text-muted autobgm-mono" :title="group.rss_url">
                {{ group.rss_url }}
              </p>
            </div>
            <MoeButton size="sm" color="primary" @click="subscribeAnibtGroup(group)">
              订阅
            </MoeButton>
          </div>
        </div>
        <MoeEmptyState
          v-else
          title="暂无活跃字幕组"
          description="AniBT 上当前没有收录该番剧的可用字幕组 RSS。"
        />
      </div>

      <div v-else-if="anibtResults.length > 0" class="grid max-h-[55vh] gap-2.5 overflow-y-auto pr-1">
        <button
          v-for="item in anibtResults"
          :key="item.bgm_id"
          type="button"
          class="flex items-center gap-3 rounded-xl border border-line bg-surface p-3 text-left transition hover:border-primary"
          @click="selectAnibtAnime(item)"
        >
          <img
            v-if="item.image"
            :src="item.image"
            :alt="item.name_cn || item.name"
            class="autobgm-poster-sm"
            loading="lazy"
          />
          <div class="min-w-0 flex-1">
            <p class="truncate text-sm font-semibold">{{ item.name_cn || item.name }}</p>
            <p v-if="item.name_cn && item.name" class="truncate text-xs text-muted">{{ item.name }}</p>
            <div class="mt-1 flex flex-wrap items-center gap-1.5">
              <MoeBadge color="primary" variant="flat">BGM #{{ item.bgm_id }}</MoeBadge>
              <MoeBadge v-if="item.year" color="default">{{ item.year }}</MoeBadge>
              <MoeBadge v-if="item.total_episodes > 0" color="secondary">{{ item.total_episodes }} 话</MoeBadge>
              <MoeBadge v-if="item.rating > 0" color="warning" variant="flat">{{ item.rating.toFixed(1) }}</MoeBadge>
            </div>
          </div>
          <MoeBadge color="primary">选择字幕组</MoeBadge>
        </button>
      </div>

      <MoeEmptyState
        v-else-if="!anibtSearching"
        title="搜索 AniBT 番剧"
        description="支持中文、日文、罗马音或纯数字 Bangumi ID。"
        icon="search"
      />

      <template #footer="{ close }">
        <div class="flex justify-end">
          <MoeButton variant="bordered" color="default" @click="close">关闭</MoeButton>
        </div>
      </template>
    </MoeDialog>

    <!-- Mikan Search Dialog -->
    <MoeDialog
      v-model:open="mikanDialogOpen"
      title="Mikan 搜索"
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
              <MoeBadge v-if="item.year" color="default">{{ item.year }}</MoeBadge>
              <MoeBadge v-if="item.total_episodes" color="secondary" variant="flat">共 {{ item.total_episodes }} 集</MoeBadge>
              <MoeBadge v-if="item.episode_count" color="success" variant="flat">{{ item.episode_count }} 条资源</MoeBadge>
              <MoeBadge v-if="item.bangumi_id" color="primary">BGM #{{ item.bangumi_id }}</MoeBadge>
            </div>
            <p class="mt-1 truncate text-xs text-muted autobgm-mono" :title="item.rss_url">
              {{ item.rss_url }}
            </p>
          </div>
          <MoeButton size="sm" color="primary" @click="subscribeMikanItem(item)">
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
      :title="editingId !== null ? '编辑订阅' : '确认添加订阅'"
      close-label="取消"
      :show-close-action="false"
      size="lg"
    >
      <form id="subscription-form" class="grid gap-4" @submit.prevent="saveSubscription">
        <div class="grid gap-4 sm:grid-cols-2">
          <MoeInput v-model="form.title" label="番剧标题 *" placeholder="用于 Jellyfin 目录命名" />
          <div class="flex items-end gap-2">
            <div class="min-w-0 flex-1">
              <MoeInput v-model="form.year" label="年份" placeholder="例如：2025" />
            </div>
            <MoeButton
              type="button"
              variant="flat"
              color="secondary"
              :loading="resolving"
              @click="resolveMetadata(false)"
            >
              <Sparkles class="size-4" />
              自动获取年份/元数据
            </MoeButton>
          </div>
        </div>

        <MoeInput
          v-model="form.rss_url"
          label="RSS 订阅地址 *"
          placeholder="https://mikanani.me/RSS/Bangumi?bangumiId=...&subgroupid=..."
        />

        <div class="grid gap-4 sm:grid-cols-4">
          <MoeNumberInput v-model="form.season" label="季数 (Season)" :min="0" :max="99" />
          <MoeSelect v-model="form.episode_type" label="条目类型" :options="episodeTypeOptions" />
          <MoeSelect v-model="airWeekdayString" label="放送星期" :options="weekdayOptions" />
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

        <!-- Downloaded episodes & local media scan -->
        <div class="grid gap-3 rounded-xl border border-line bg-surface-raised p-3">
          <div class="grid gap-4 sm:grid-cols-3">
            <MoeNumberInput
              v-model="form.start_episode"
              label="跳过至第几话"
              :min="0"
              :max="9999"
              description="跳过 ≤ 此集数的资源，0 不限制"
            />
            <MoeNumberInput
              v-model="form.total_episodes"
              label="总集数"
              :min="0"
              :max="9999"
              description="用于显示下载进度，0 为未知"
            />
            <div class="flex flex-col justify-center gap-1">
              <MoeSwitch v-model="form.skip_existing" label="跳过媒体库已有集数" />
              <p class="text-xs text-muted">自动检测目标目录已有集数并仅补全缺失集</p>
            </div>
          </div>

          <div class="grid gap-2 border-t border-line pt-2.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-xs font-medium text-muted">本地媒体目录检测</span>
              <div class="flex items-center gap-2">
                <MoeButton
                  v-if="localScan && localScan.max_episode > 0"
                  type="button"
                  size="sm"
                  variant="flat"
                  color="secondary"
                  @click="form.start_episode = localScan.max_episode"
                >
                  设为已下载至最大集 (E{{ localScan.max_episode }})
                </MoeButton>
                <MoeButton
                  type="button"
                  size="sm"
                  variant="bordered"
                  color="default"
                  :loading="scanningLocal"
                  @click="scanLocal"
                >
                  <FolderSearch class="size-3.5" />
                  扫描本地目录
                </MoeButton>
              </div>
            </div>

            <div v-if="localScan" class="grid gap-1 text-xs">
              <p v-if="localScan.folder" class="truncate text-muted autobgm-mono" :title="localScan.folder">
                {{ localScan.folder }}
              </p>
              <div v-if="localScan.episodes.length > 0" class="flex flex-wrap items-center gap-1.5">
                <span class="text-muted">已存在：</span>
                <MoeBadge v-for="ep in localScan.episodes" :key="ep" color="success" variant="flat">
                  E{{ String(ep).padStart(2, '0') }}
                </MoeBadge>
              </div>
              <p v-else class="text-muted">
                {{ localScan.exists ? '目录中暂未检测到视频文件。' : '目标目录尚未创建。' }}
              </p>
              <div v-if="localScan.missing.length > 0" class="flex flex-wrap items-center gap-1.5">
                <span class="font-medium text-warning">缺失集数：</span>
                <MoeBadge v-for="ep in localScan.missing" :key="`m-${ep}`" color="warning" variant="flat">
                  E{{ String(ep).padStart(2, '0') }}
                </MoeBadge>
              </div>
            </div>
          </div>
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <div class="grid gap-1">
            <MoeInput
              v-model="form.filter_regex"
              label="包含正则 (Filter Regex)"
              placeholder="例如：1080p|CHS"
            />
            <p v-if="filterRegexResult.error" class="text-xs text-danger">
              正则无效：{{ filterRegexResult.error }}
            </p>
          </div>
          <div class="grid gap-1">
            <MoeInput
              v-model="form.exclude_regex"
              label="排除正则 (Exclude Regex)"
              placeholder="例如：720p|合集|BIG5"
            />
            <p v-if="excludeRegexResult.error" class="text-xs text-danger">
              正则无效：{{ excludeRegexResult.error }}
            </p>
          </div>
        </div>

        <!-- Live RSS filter preview -->
        <div class="grid gap-2 rounded-xl border border-line bg-surface-raised p-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <span class="text-xs font-medium">实时过滤预览</span>
              <MoeBadge v-if="rssPreviewItems.length > 0" color="primary" variant="flat">
                将下载 {{ matchedCount }} / 共 {{ rssPreviewItems.length }} 条
              </MoeBadge>
            </div>
            <MoeButton
              type="button"
              size="sm"
              variant="bordered"
              color="default"
              :loading="loadingPreview"
              @click="loadRSSPreview"
            >
              <RefreshCw class="size-3.5" />
              刷新预览
            </MoeButton>
          </div>

          <p v-if="rssPreviewError" class="text-xs text-danger">
            拉取 RSS 预览失败：{{ rssPreviewError }}
          </p>
          <div
            v-else-if="evaluatedPreview.length > 0"
            class="grid max-h-56 gap-1.5 overflow-y-auto pr-1"
          >
            <div
              v-for="(item, idx) in evaluatedPreview"
              :key="item.guid || idx"
              class="flex items-center gap-2 rounded-lg border border-line bg-surface px-2.5 py-1.5 text-xs"
              :class="item.status === 'matched' ? '' : 'opacity-70'"
            >
              <MoeBadge v-if="item.effectiveEp >= 0" color="default" variant="flat">
                E{{ String(item.effectiveEp).padStart(2, '0') }}
              </MoeBadge>
              <MoeBadge v-if="item.revision > 1" color="warning" variant="flat">
                v{{ item.revision }}
              </MoeBadge>
              <MoeBadge :color="previewBadgeColor(item.status)" variant="flat">
                {{ previewStatusLabel(item.status) }}
              </MoeBadge>
              <span class="min-w-0 flex-1 truncate" :title="item.title">{{ item.title }}</span>
            </div>
          </div>
          <p v-else class="text-xs text-muted">
            {{ loadingPreview ? '正在拉取 RSS 条目...' : '填写 RSS 地址并点击「刷新预览」以实时检查过滤效果。' }}
          </p>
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
