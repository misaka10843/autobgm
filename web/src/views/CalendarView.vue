<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  MoeBadge,
  MoeButton,
  MoeCard,
  MoeEmptyState,
  MoeSelect,
  MoeSpinner,
  type MoeOption,
} from '@moetopia/ui'
import { ChevronLeft, ChevronRight, RefreshCw, Rss, Search, Star } from '@lucide/vue'
import { api } from '../api'
import { useToast } from '../composables/useToast'
import type {
  AniBTSeasonAnimeItem,
  AniBTSeasonCatalog,
  BangumiSubject,
  CalendarDay,
  Subscription,
} from '../types'
import { errorMessage } from '../utils/format'

const emit = defineEmits<{
  searchMikan: [title: string]
  openAnibt: [bgmId: number]
}>()

const toast = useToast()

const WEEKDAYS = ['周一', '周二', '周三', '周四', '周五', '周六', '周日']

type CalendarMode = 'anibt' | 'mine' | 'bangumi'

const mode = ref<CalendarMode>('anibt')
const now = ref(new Date())
let clockTimer: number | undefined

const todayWeekday = computed(() => (now.value.getDay() + 6) % 7)
const selectedWeekday = ref((new Date().getDay() + 6) % 7)

const rollingWeek = computed(() => {
  const base = now.value
  return Array.from({ length: 7 }, (_, offset) => {
    const d = new Date(base.getFullYear(), base.getMonth(), base.getDate() + offset)
    const wd = (d.getDay() + 6) % 7
    const month = d.getMonth() + 1
    const day = d.getDate()
    return {
      offset,
      dateNum: day,
      monthDay: `${month}/${day}`,
      weekday: wd,
      label: WEEKDAYS[wd],
      isToday: offset === 0,
    }
  })
})

const selectedDay = computed(
  () => rollingWeek.value.find((d) => d.weekday === selectedWeekday.value) ?? rollingWeek.value[0],
)

const nowTimeText = computed(() => {
  const h = String(now.value.getHours()).padStart(2, '0')
  const m = String(now.value.getMinutes()).padStart(2, '0')
  return `${h}:${m}`
})

const nowMinutes = computed(() => now.value.getHours() * 60 + now.value.getMinutes())

const loadingAnibt = ref(true)
const anibtLoaded = ref(false)
const anibtCatalog = ref<AniBTSeasonCatalog | null>(null)
const selectedSeason = ref('')

const loadingMine = ref(false)
const mineLoaded = ref(false)
const subscriptions = ref<Subscription[]>([])

const loadingBangumi = ref(false)
const bangumiLoaded = ref(false)
const bangumiDays = ref<CalendarDay[]>([])

const seasonOptions = computed<MoeOption[]>(() =>
  (anibtCatalog.value?.available_seasons ?? []).map((s) => ({
    value: s,
    label: s === anibtCatalog.value?.current_season ? `${s} (当季)` : s,
  })),
)

const currentSeasonIdx = computed(() => {
  const list = anibtCatalog.value?.available_seasons ?? []
  return list.indexOf(selectedSeason.value)
})

function formatClock(unixSeconds: number): { text: string; minutes: number } | null {
  if (!unixSeconds || unixSeconds <= 0) return null
  const d = new Date(unixSeconds * 1000)
  if (Number.isNaN(d.getTime())) return null
  const h = d.getHours()
  const m = d.getMinutes()
  return {
    text: `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}`,
    minutes: h * 60 + m,
  }
}

function formatCountdown(deltaMinutes: number): string {
  if (deltaMinutes <= 0) return '即将播出'
  if (deltaMinutes < 60) return `${deltaMinutes} 分钟后`
  const h = Math.floor(deltaMinutes / 60)
  const m = deltaMinutes % 60
  return m === 0 ? `${h} 小时后` : `${h} 小时 ${m} 分后`
}

interface ScheduledAnime extends AniBTSeasonAnimeItem {
  timeText: string
  minutes: number | null
  state: 'tbd' | 'aired' | 'upcoming' | 'next'
  countdown: string
}

const anibtCountByWeekday = computed(() => {
  const map: Record<number, number> = {}
  for (const day of anibtCatalog.value?.by_weekday ?? []) {
    map[day.weekday] = day.animes.length
  }
  return map
})

const mineCountByWeekday = computed(() => {
  const map: Record<number, number> = {}
  for (const sub of subscriptions.value) {
    if (!sub.enabled) continue
    if (sub.air_weekday >= 0 && sub.air_weekday <= 6) {
      map[sub.air_weekday] = (map[sub.air_weekday] ?? 0) + 1
    }
  }
  return map
})

const bangumiCountByWeekday = computed(() => {
  const map: Record<number, number> = {}
  for (const day of bangumiDays.value) {
    map[day.weekday] = day.items.length
  }
  return map
})

function countForWeekday(wd: number): number {
  if (mode.value === 'anibt') return anibtCountByWeekday.value[wd] ?? 0
  if (mode.value === 'mine') return mineCountByWeekday.value[wd] ?? 0
  return bangumiCountByWeekday.value[wd] ?? 0
}

const selectedAnibtItems = computed<ScheduledAnime[]>(() => {
  const day = anibtCatalog.value?.by_weekday.find((d) => d.weekday === selectedWeekday.value)
  if (!day) return []
  const isToday = selectedWeekday.value === todayWeekday.value

  const enriched: ScheduledAnime[] = day.animes.map((item) => {
    const parsed = formatClock(item.airing_at)
    return {
      ...item,
      timeText: parsed ? parsed.text : '待公布',
      minutes: parsed ? parsed.minutes : null,
      state: parsed ? 'upcoming' : 'tbd',
      countdown: '',
    }
  })

  enriched.sort((a, b) => {
    if (a.minutes === null && b.minutes === null) return a.bgm_id - b.bgm_id
    if (a.minutes === null) return -1
    if (b.minutes === null) return 1
    return a.minutes - b.minutes
  })

  let nextAssigned = false
  for (const item of enriched) {
    if (item.minutes === null) {
      item.state = 'tbd'
      continue
    }
    if (isToday) {
      if (item.minutes <= nowMinutes.value) {
        item.state = 'aired'
      } else if (!nextAssigned) {
        item.state = 'next'
        item.countdown = formatCountdown(item.minutes - nowMinutes.value)
        nextAssigned = true
      } else {
        item.state = 'upcoming'
      }
    } else if (!nextAssigned) {
      item.state = 'next'
      item.countdown = selectedDay.value.label
      nextAssigned = true
    } else {
      item.state = 'upcoming'
    }
  }
  return enriched
})

const nextUpAnime = computed<ScheduledAnime | null>(
  () => selectedAnibtItems.value.find((i) => i.state === 'next') ?? null,
)

const timelineStats = computed(() => {
  let aired = 0
  let upcoming = 0
  let tbd = 0
  for (const item of selectedAnibtItems.value) {
    if (item.state === 'tbd') tbd++
    else if (item.state === 'aired') aired++
    else upcoming++
  }
  return { aired, upcoming, tbd }
})

const timelineNodes = computed(() => {
  const seen = new Set<string>()
  const nodes: { text: string; minutes: number; isNext: boolean; isAired: boolean }[] = []
  for (const item of selectedAnibtItems.value) {
    if (item.minutes === null || seen.has(item.timeText)) continue
    seen.add(item.timeText)
    nodes.push({
      text: item.timeText,
      minutes: item.minutes,
      isNext: item.state === 'next',
      isAired: item.state === 'aired',
    })
  }
  return nodes
})

const selectedMineSubs = computed(() =>
  subscriptions.value.filter((s) => s.enabled && s.air_weekday === selectedWeekday.value),
)

const unscheduledMineSubs = computed(() =>
  subscriptions.value.filter(
    (s) => s.enabled && (typeof s.air_weekday !== 'number' || s.air_weekday < 0 || s.air_weekday > 6),
  ),
)

const selectedBangumiItems = computed<BangumiSubject[]>(() => {
  const day = bangumiDays.value.find((d) => d.weekday === selectedWeekday.value)
  return day?.items ?? []
})

const headerItemCount = computed(() => {
  if (mode.value === 'anibt') return selectedAnibtItems.value.length
  if (mode.value === 'mine') return selectedMineSubs.value.length
  return selectedBangumiItems.value.length
})

const activeLoading = computed(() => {
  if (mode.value === 'anibt') return loadingAnibt.value
  if (mode.value === 'mine') return loadingMine.value
  return loadingBangumi.value
})

async function loadAnibtSeason(season?: string) {
  loadingAnibt.value = true
  try {
    const data = await api.getAniBTSeasons(season || undefined)
    anibtCatalog.value = data
    selectedSeason.value = data.requested_season || data.current_season || ''
    anibtLoaded.value = true
  } catch (err) {
    toast.error('加载 AniBT 季度新番失败', errorMessage(err))
  } finally {
    loadingAnibt.value = false
  }
}

async function loadMine() {
  loadingMine.value = true
  try {
    subscriptions.value = (await api.listSubscriptions()) ?? []
    mineLoaded.value = true
  } catch (err) {
    toast.error('加载订阅列表失败', errorMessage(err))
  } finally {
    loadingMine.value = false
  }
}

async function loadBangumi() {
  loadingBangumi.value = true
  try {
    bangumiDays.value = (await api.getBangumiCalendar()) ?? []
    bangumiLoaded.value = true
  } catch (err) {
    toast.error('加载 Bangumi 放送表失败', errorMessage(err))
  } finally {
    loadingBangumi.value = false
  }
}

function switchMode(next: CalendarMode) {
  mode.value = next
  if (next === 'anibt' && !anibtLoaded.value) void loadAnibtSeason()
  if (next === 'mine' && !mineLoaded.value) void loadMine()
  if (next === 'bangumi' && !bangumiLoaded.value) void loadBangumi()
}

function handleSeasonChange(val: string | undefined) {
  if (!val || val === selectedSeason.value) return
  void loadAnibtSeason(val)
}

function stepSeason(delta: number) {
  const list = anibtCatalog.value?.available_seasons ?? []
  const idx = currentSeasonIdx.value
  if (idx < 0) return
  const next = list[idx + delta]
  if (next) void loadAnibtSeason(next)
}

function refreshActive() {
  if (mode.value === 'anibt') void loadAnibtSeason(selectedSeason.value || undefined)
  else if (mode.value === 'mine') void loadMine()
  else void loadBangumi()
}

function displaySubjectTitle(item: BangumiSubject) {
  return item.name_cn || item.name
}

onMounted(() => {
  void loadAnibtSeason()
  clockTimer = window.setInterval(() => {
    now.value = new Date()
  }, 30_000)
})

onUnmounted(() => {
  if (clockTimer !== undefined) {
    window.clearInterval(clockTimer)
  }
})
</script>

<template>
  <div class="grid gap-5">
    <!-- Header row -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-baseline gap-3">
        <h1 class="text-2xl font-bold tracking-tight">
          {{ selectedDay.isToday ? '今日放送' : `${selectedDay.label}放送` }}
        </h1>
        <span class="text-sm text-muted">
          {{ selectedDay.monthDay }} {{ selectedDay.label }} · {{ headerItemCount }} 部
        </span>
      </div>

      <div class="flex flex-wrap items-end gap-2">
        <div class="inline-flex rounded-xl border border-line bg-surface p-0.5">
          <button
            type="button"
            class="rounded-lg px-3 py-1.5 text-xs font-medium transition"
            :class="mode === 'anibt' ? 'bg-primary text-on-primary' : 'text-muted hover:text-foreground'"
            @click="switchMode('anibt')"
          >
            新番放送
          </button>
          <button
            type="button"
            class="rounded-lg px-3 py-1.5 text-xs font-medium transition"
            :class="mode === 'mine' ? 'bg-primary text-on-primary' : 'text-muted hover:text-foreground'"
            @click="switchMode('mine')"
          >
            我的追番
          </button>
          <button
            type="button"
            class="rounded-lg px-3 py-1.5 text-xs font-medium transition"
            :class="mode === 'bangumi' ? 'bg-primary text-on-primary' : 'text-muted hover:text-foreground'"
            @click="switchMode('bangumi')"
          >
            Bangumi
          </button>
        </div>

        <template v-if="mode === 'anibt' && seasonOptions.length > 0">
          <MoeButton
            size="sm"
            variant="bordered"
            color="default"
            icon-only
            aria-label="上一季度"
            :disabled="currentSeasonIdx <= 0"
            @click="stepSeason(-1)"
          >
            <ChevronLeft class="size-4" />
          </MoeButton>
          <div class="w-40">
            <MoeSelect
              :model-value="selectedSeason"
              label="季度"
              :options="seasonOptions"
              @update:model-value="handleSeasonChange"
            />
          </div>
          <MoeButton
            size="sm"
            variant="bordered"
            color="default"
            icon-only
            aria-label="下一季度"
            :disabled="currentSeasonIdx < 0 || currentSeasonIdx >= seasonOptions.length - 1"
            @click="stepSeason(1)"
          >
            <ChevronRight class="size-4" />
          </MoeButton>
        </template>

        <MoeButton
          size="sm"
          variant="bordered"
          color="default"
          :loading="activeLoading"
          @click="refreshActive"
        >
          <RefreshCw class="size-3.5" />
          刷新
        </MoeButton>
      </div>
    </div>

    <!-- 7-day rolling strip -->
    <div class="grid grid-cols-7 gap-2 overflow-x-auto pb-1">
      <button
        v-for="day in rollingWeek"
        :key="day.offset"
        type="button"
        class="relative flex min-w-[96px] items-center gap-2.5 rounded-xl border px-3 py-2.5 text-left transition"
        :class="
          selectedWeekday === day.weekday
            ? 'border-primary bg-primary/10 shadow-sm'
            : 'border-line bg-surface hover:border-primary/40'
        "
        @click="selectedWeekday = day.weekday"
      >
        <span
          class="text-lg font-bold tabular-nums leading-none"
          :class="selectedWeekday === day.weekday ? 'text-primary' : ''"
        >
          {{ day.dateNum }}
        </span>
        <div class="min-w-0 leading-tight">
          <p class="text-xs font-semibold">{{ day.label }}</p>
          <p class="text-[11px] text-muted">{{ countForWeekday(day.weekday) }} 部</p>
        </div>
        <span
          v-if="day.isToday"
          class="absolute right-1.5 top-1 rounded-full bg-primary px-1.5 py-0.5 text-[10px] font-semibold leading-none text-on-primary"
        >
          今天
        </span>
      </button>
    </div>

    <!-- Live timeline bar (AniBT mode) -->
    <MoeCard v-if="mode === 'anibt' && selectedAnibtItems.length > 0" padding="md">
      <div class="flex flex-col gap-4 lg:flex-row lg:items-center">
        <!-- Clock & summary -->
        <div class="shrink-0 lg:w-44">
          <p class="text-xs text-muted">现在</p>
          <p class="text-2xl font-bold tabular-nums text-primary">{{ nowTimeText }}</p>
          <p class="mt-0.5 text-xs text-muted">
            已播 {{ timelineStats.aired }} · 待播 {{ timelineStats.upcoming }} · 时间未定 {{ timelineStats.tbd }}
          </p>
        </div>

        <!-- Horizontal timeline -->
        <div class="min-w-0 flex-1 overflow-x-auto">
          <div class="relative flex min-w-[320px] items-center gap-6 px-2 py-4">
            <div class="pointer-events-none absolute left-2 right-2 top-1/2 border-t border-dashed border-line" />
            <div
              v-for="node in timelineNodes"
              :key="node.text"
              class="relative z-10 flex flex-col items-center gap-1.5"
            >
              <span
                class="text-[11px] font-medium tabular-nums"
                :class="node.isNext ? 'text-primary font-bold' : node.isAired ? 'text-muted/60' : 'text-muted'"
              >
                {{ node.text }}
              </span>
              <span
                class="block rounded-full transition"
                :class="
                  node.isNext
                    ? 'size-3.5 border-2 border-primary bg-surface ring-4 ring-primary/20'
                    : node.isAired
                      ? 'size-2 bg-muted/40'
                      : 'size-2.5 border border-line bg-surface'
                "
              />
            </div>
          </div>
        </div>

        <!-- Next-up spotlight -->
        <div
          v-if="nextUpAnime"
          class="flex shrink-0 items-center gap-3 rounded-xl border border-line bg-surface-raised p-2.5 lg:w-80"
        >
          <img
            v-if="nextUpAnime.cover"
            :src="nextUpAnime.cover"
            :alt="nextUpAnime.title"
            class="h-14 w-10 shrink-0 rounded-md object-cover"
          />
          <div class="min-w-0 flex-1">
            <p class="truncate text-[11px] font-medium text-primary">
              下一部 · {{ nextUpAnime.timeText }} · {{ nextUpAnime.countdown }}
            </p>
            <p class="truncate text-sm font-semibold" :title="nextUpAnime.title">
              {{ nextUpAnime.title }}
            </p>
            <p class="truncate text-xs text-muted">
              {{ nextUpAnime.episodes > 0 ? `共 ${nextUpAnime.episodes} 集` : nextUpAnime.format || 'TV动画' }}
            </p>
          </div>
          <MoeButton size="sm" variant="bordered" color="default" @click="emit('openAnibt', nextUpAnime.bgm_id)">
            <Rss class="size-3.5" />
            订阅
          </MoeButton>
        </div>
      </div>
    </MoeCard>

    <!-- Loading state -->
    <div v-if="activeLoading" class="flex justify-center py-12">
      <MoeSpinner label="正在加载放送日程..." />
    </div>

    <!-- AniBT Poster Wall -->
    <template v-else-if="mode === 'anibt'">
      <MoeCard v-if="selectedAnibtItems.length === 0">
        <MoeEmptyState
          :title="`${selectedDay.label}暂无放送新番`"
          description="可切换上方日期或季度查看更多番剧。"
        />
      </MoeCard>

      <div
        v-else
        class="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6"
      >
        <div
          v-for="item in selectedAnibtItems"
          :key="item.bgm_id"
          class="group flex cursor-pointer flex-col overflow-hidden rounded-xl border bg-surface transition hover:-translate-y-0.5 hover:border-primary/60"
          :class="
            item.state === 'next'
              ? 'border-primary ring-1 ring-primary/40'
              : 'border-line'
          "
          @click="emit('openAnibt', item.bgm_id)"
        >
          <div class="relative aspect-[2/3] w-full overflow-hidden bg-surface-raised">
            <img
              v-if="item.cover"
              :src="item.cover"
              :alt="item.title"
              class="size-full object-cover transition duration-300 group-hover:scale-105"
              loading="lazy"
            />
            <div v-else class="flex size-full items-center justify-center text-xs font-semibold text-muted">
              BGM #{{ item.bgm_id }}
            </div>

            <span
              class="absolute left-2 top-2 rounded-full px-2 py-0.5 text-[11px] font-semibold tabular-nums backdrop-blur-sm"
              :class="
                item.state === 'next'
                  ? 'bg-primary text-on-primary'
                  : 'bg-black/65 text-white'
              "
            >
              {{ item.timeText }}
            </span>

            <button
              type="button"
              class="absolute bottom-2 right-2 flex size-8 items-center justify-center rounded-lg bg-black/65 text-white backdrop-blur-sm transition hover:bg-primary hover:text-on-primary"
              :aria-label="`订阅 ${item.title}`"
              @click.stop="emit('openAnibt', item.bgm_id)"
            >
              <Rss class="size-4" />
            </button>
          </div>

          <div class="flex flex-1 flex-col gap-1 p-2.5">
            <h3 class="line-clamp-2 text-sm font-semibold leading-snug" :title="item.title">
              {{ item.title }}
            </h3>
            <p v-if="item.japanese_title" class="truncate text-[11px] text-muted" :title="item.japanese_title">
              {{ item.japanese_title }}
            </p>
            <div class="mt-auto flex flex-wrap items-center gap-1.5 pt-1 text-[11px] text-muted">
              <span v-if="item.episodes > 0">第{{ item.episodes }}集</span>
              <span v-if="item.rating > 0" class="inline-flex items-center gap-0.5 text-warning">
                <Star class="size-3 fill-current" />
                {{ item.rating.toFixed(1) }}
              </span>
            </div>
            <p
              class="text-[11px] font-medium"
              :class="
                item.state === 'next'
                  ? 'text-primary'
                  : item.has_release
                    ? 'text-success'
                    : 'text-muted'
              "
            >
              <template v-if="item.state === 'next'">• 下一部 · {{ item.countdown }}</template>
              <template v-else-if="item.has_release">• {{ item.rss_release_count }} 条资源</template>
              <template v-else-if="item.state === 'aired'">• 已播出</template>
              <template v-else>• 待播出</template>
            </p>
          </div>
        </div>
      </div>
    </template>

    <!-- My Subscriptions Poster Wall -->
    <template v-else-if="mode === 'mine'">
      <MoeCard v-if="selectedMineSubs.length === 0">
        <MoeEmptyState
          :title="`${selectedDay.label}暂无追番更新`"
          description="切换上方日期查看其他日子的追番订阅。"
        />
      </MoeCard>

      <div
        v-else
        class="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6"
      >
        <div
          v-for="sub in selectedMineSubs"
          :key="sub.id"
          class="flex flex-col overflow-hidden rounded-xl border border-line bg-surface"
        >
          <div class="relative aspect-[2/3] w-full overflow-hidden bg-surface-raised">
            <img
              v-if="sub.poster_url"
              :src="sub.poster_url"
              :alt="sub.title"
              class="size-full object-cover"
              loading="lazy"
            />
            <div v-else class="flex size-full items-center justify-center text-xs font-semibold text-muted">
              BGM
            </div>
            <span class="absolute left-2 top-2 rounded-full bg-black/65 px-2 py-0.5 text-[11px] font-semibold text-white backdrop-blur-sm">
              {{ sub.episode_type === 'movie' ? '剧场版' : `S${String(sub.season || 1).padStart(2, '0')}` }}
            </span>
          </div>
          <div class="flex flex-1 flex-col gap-1 p-2.5">
            <h3 class="line-clamp-2 text-sm font-semibold leading-snug" :title="sub.title">
              {{ sub.title }}
            </h3>
            <div class="mt-auto flex flex-wrap items-center gap-1 pt-1">
              <MoeBadge v-if="sub.subgroup" color="info" variant="flat">{{ sub.subgroup }}</MoeBadge>
              <MoeBadge v-if="sub.start_episode > 0" color="success" variant="flat">
                已下至 E{{ sub.start_episode }}
              </MoeBadge>
            </div>
          </div>
        </div>
      </div>

      <MoeCard v-if="unscheduledMineSubs.length > 0" padding="md">
        <div class="mb-3 flex items-center justify-between">
          <h3 class="text-sm font-semibold">未排期订阅</h3>
          <MoeBadge color="default" variant="flat">{{ unscheduledMineSubs.length }} 部</MoeBadge>
        </div>
        <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <div
            v-for="sub in unscheduledMineSubs"
            :key="sub.id"
            class="flex items-center gap-3 rounded-xl border border-line bg-surface p-2.5"
          >
            <img
              v-if="sub.poster_url"
              :src="sub.poster_url"
              :alt="sub.title"
              class="autobgm-poster-sm"
              loading="lazy"
            />
            <div class="min-w-0 flex-1">
              <p class="truncate text-sm font-semibold">{{ sub.title }}</p>
              <p class="truncate text-xs text-muted">{{ sub.subgroup || '未指定字幕组' }}</p>
            </div>
          </div>
        </div>
      </MoeCard>
    </template>

    <!-- Bangumi.tv Poster Wall -->
    <template v-else>
      <MoeCard v-if="selectedBangumiItems.length === 0">
        <MoeEmptyState
          :title="`${selectedDay.label}暂无 Bangumi 条目`"
          description="请检查 Bangumi API 与代理配置后刷新重试。"
        />
      </MoeCard>

      <div
        v-else
        class="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6"
      >
        <div
          v-for="item in selectedBangumiItems"
          :key="item.id"
          class="flex flex-col overflow-hidden rounded-xl border border-line bg-surface"
        >
          <div class="relative aspect-[2/3] w-full overflow-hidden bg-surface-raised">
            <img
              v-if="item.poster_url"
              :src="item.poster_url"
              :alt="displaySubjectTitle(item)"
              class="size-full object-cover"
              loading="lazy"
            />
            <div v-else class="flex size-full items-center justify-center text-xs font-semibold text-muted">
              #{{ item.id }}
            </div>
          </div>
          <div class="flex flex-1 flex-col gap-1.5 p-2.5">
            <h3 class="line-clamp-2 text-sm font-semibold leading-snug" :title="displaySubjectTitle(item)">
              {{ displaySubjectTitle(item) }}
            </h3>
            <p v-if="item.date" class="text-[11px] text-muted">{{ item.date }}</p>
            <div class="mt-auto flex items-center gap-1.5 pt-1">
              <MoeButton size="sm" color="primary" variant="flat" @click="emit('openAnibt', item.id)">
                <Rss class="size-3" />
                AniBT
              </MoeButton>
              <MoeButton size="sm" variant="bordered" color="default" @click="emit('searchMikan', displaySubjectTitle(item))">
                <Search class="size-3" />
                Mikan
              </MoeButton>
            </div>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>
