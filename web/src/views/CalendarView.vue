<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  MoeBadge,
  MoeButton,
  MoeCard,
  MoeEmptyState,
  MoePageHeading,
  MoeSelect,
  MoeSpinner,
  MoeTabs,
  type MoeOption,
} from '@moetopia/ui'
import { RefreshCw, Search, Sparkles } from '@lucide/vue'
import { api } from '../api'
import { useToast } from '../composables/useToast'
import type {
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
const todayWeekday = (new Date().getDay() + 6) % 7

const activeTab = ref('mine')
const tabItems: MoeOption[] = [
  { value: 'mine', label: '我的追番日历' },
  { value: 'anibt', label: 'AniBT 季度新番' },
  { value: 'seasonal', label: '本季新番放送表' },
]

const loadingMine = ref(true)
const loadingSeasonal = ref(false)
const seasonalLoaded = ref(false)
const loadingAnibt = ref(false)
const anibtLoaded = ref(false)

const subscriptions = ref<Subscription[]>([])
const seasonalDays = ref<CalendarDay[]>([])
const anibtCatalog = ref<AniBTSeasonCatalog | null>(null)
const selectedSeason = ref('')

const seasonOptions = computed<MoeOption[]>(() =>
  (anibtCatalog.value?.available_seasons ?? []).map((s) => ({ value: s, label: s })),
)

const myGroups = computed(() => {
  const groups: { key: string; weekday: number; label: string; items: Subscription[] }[] =
    WEEKDAYS.map((label, idx) => ({
      key: `wd-${idx}`,
      weekday: idx,
      label,
      items: subscriptions.value.filter((s) => s.enabled && s.air_weekday === idx),
    }))

  const unscheduled = subscriptions.value.filter(
    (s) => s.enabled && (typeof s.air_weekday !== 'number' || s.air_weekday < 0 || s.air_weekday > 6),
  )
  if (unscheduled.length > 0) {
    groups.push({
      key: 'wd-unknown',
      weekday: -1,
      label: '未排期',
      items: unscheduled,
    })
  }
  return groups
})

async function loadMine() {
  loadingMine.value = true
  try {
    subscriptions.value = (await api.listSubscriptions()) ?? []
  } catch (err) {
    toast.error('加载订阅列表失败', errorMessage(err))
  } finally {
    loadingMine.value = false
  }
}

async function loadSeasonal() {
  loadingSeasonal.value = true
  try {
    seasonalDays.value = (await api.getBangumiCalendar()) ?? []
    seasonalLoaded.value = true
  } catch (err) {
    toast.error('加载本季放送表失败', errorMessage(err))
  } finally {
    loadingSeasonal.value = false
  }
}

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

function handleSeasonChange(val: string | undefined) {
  if (!val || val === selectedSeason.value) return
  void loadAnibtSeason(val)
}

function handleTabChange(val: string | undefined) {
  if (!val) return
  activeTab.value = val
  if (val === 'anibt' && !anibtLoaded.value) {
    void loadAnibtSeason()
  } else if (val === 'seasonal' && !seasonalLoaded.value) {
    void loadSeasonal()
  }
}

function refreshActive() {
  if (activeTab.value === 'mine') {
    void loadMine()
  } else if (activeTab.value === 'anibt') {
    void loadAnibtSeason(selectedSeason.value || undefined)
  } else {
    void loadSeasonal()
  }
}

function displaySubjectTitle(item: BangumiSubject) {
  return item.name_cn || item.name
}

onMounted(loadMine)
</script>

<template>
  <div class="grid gap-6">
    <MoePageHeading
      title="番剧日历"
      description="按星期查看我的追番更新与 Bangumi.tv 当季新番放送表，一键跳转 Mikan 搜索订阅。"
    >
      <template #actions>
        <MoeButton
          variant="bordered"
          color="default"
          :loading="activeTab === 'mine' ? loadingMine : activeTab === 'anibt' ? loadingAnibt : loadingSeasonal"
          @click="refreshActive"
        >
          <RefreshCw class="size-4" />
          刷新
        </MoeButton>
      </template>
    </MoePageHeading>

    <MoeTabs
      label="日历视图切换"
      :model-value="activeTab"
      :items="tabItems"
      variant="segmented"
      @update:model-value="handleTabChange"
    >
      <template #mine>
        <div v-if="loadingMine" class="flex justify-center py-12">
          <MoeSpinner label="正在加载我的追番日历..." />
        </div>

        <MoeCard v-else-if="subscriptions.filter((s) => s.enabled).length === 0">
          <MoeEmptyState
            title="暂无启用的追番订阅"
            description="在「追番订阅」中添加番剧后，将按放送星期展示在此日历中。"
          />
        </MoeCard>

        <div v-else class="grid gap-4 pt-4">
          <MoeCard
            v-for="group in myGroups"
            :key="group.key"
            padding="md"
          >
            <div class="mb-3 flex items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <h3 class="text-base font-semibold">{{ group.label }}</h3>
                <MoeBadge v-if="group.weekday === todayWeekday" color="primary">今天</MoeBadge>
              </div>
              <MoeBadge color="default" variant="flat">{{ group.items.length }} 部</MoeBadge>
            </div>

            <div v-if="group.items.length > 0" class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              <div
                v-for="sub in group.items"
                :key="sub.id"
                class="flex gap-3 rounded-xl border border-line bg-surface p-2.5"
              >
                <img
                  v-if="sub.poster_url"
                  :src="sub.poster_url"
                  :alt="sub.title"
                  class="autobgm-poster-sm"
                  loading="lazy"
                />
                <div
                  v-else
                  class="autobgm-poster-sm flex items-center justify-center text-[10px] font-semibold text-muted"
                >
                  BGM
                </div>
                <div class="flex min-w-0 flex-1 flex-col justify-between gap-1">
                  <p class="truncate text-sm font-semibold" :title="sub.title">{{ sub.title }}</p>
                  <div class="flex flex-wrap items-center gap-1 text-xs">
                    <MoeBadge v-if="sub.year" color="default">{{ sub.year }}</MoeBadge>
                    <MoeBadge color="secondary">
                      {{ sub.episode_type === 'movie' ? '剧场版' : `S${String(sub.season || 1).padStart(2, '0')}` }}
                    </MoeBadge>
                    <MoeBadge v-if="sub.subgroup" color="info">{{ sub.subgroup }}</MoeBadge>
                    <MoeBadge v-if="sub.start_episode > 0" color="success" variant="flat">
                      已下至 E{{ sub.start_episode }}
                    </MoeBadge>
                    <MoeBadge v-if="sub.bangumi_id" color="primary" variant="flat">
                      #{{ sub.bangumi_id }}
                    </MoeBadge>
                  </div>
                </div>
              </div>
            </div>
            <p v-else class="text-xs text-muted">本日暂无追番安排</p>
          </MoeCard>
        </div>
      </template>

      <template #anibt>
        <div class="grid gap-4 pt-4">
          <div v-if="seasonOptions.length > 0" class="flex flex-wrap items-end justify-between gap-3">
            <div class="w-48">
              <MoeSelect
                :model-value="selectedSeason"
                label="选择季度"
                :options="seasonOptions"
                @update:model-value="handleSeasonChange"
              />
            </div>
            <MoeBadge v-if="anibtCatalog?.current_season" color="secondary" variant="flat">
              当前季度：{{ anibtCatalog.current_season }}
            </MoeBadge>
          </div>

          <div v-if="loadingAnibt" class="flex justify-center py-12">
            <MoeSpinner label="正在加载 AniBT 季度新番..." />
          </div>

          <MoeCard v-else-if="!anibtCatalog || anibtCatalog.by_weekday.length === 0">
            <MoeEmptyState
              title="未获取到 AniBT 季度新番"
              description="请检查 AniBT 接口或代理配置后刷新重试。"
            />
          </MoeCard>

          <MoeCard v-else v-for="day in anibtCatalog.by_weekday" :key="day.weekday" padding="md">
            <div class="mb-3 flex items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <h3 class="text-base font-semibold">{{ day.label || WEEKDAYS[day.weekday] }}</h3>
                <MoeBadge v-if="day.weekday === todayWeekday" color="primary">今天</MoeBadge>
              </div>
              <MoeBadge color="default" variant="flat">{{ day.animes.length }} 部</MoeBadge>
            </div>

            <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              <div
                v-for="item in day.animes"
                :key="item.bgm_id"
                class="flex gap-3 rounded-xl border border-line bg-surface p-2.5"
              >
                <img
                  v-if="item.cover"
                  :src="item.cover"
                  :alt="item.title"
                  class="autobgm-poster-sm"
                  loading="lazy"
                />
                <div
                  v-else
                  class="autobgm-poster-sm flex items-center justify-center text-[10px] font-semibold text-muted"
                >
                  BGM
                </div>
                <div class="flex min-w-0 flex-1 flex-col justify-between gap-1.5">
                  <div class="min-w-0">
                    <p class="truncate text-sm font-semibold" :title="item.title">
                      {{ item.title }}
                    </p>
                    <div class="mt-1 flex flex-wrap items-center gap-1 text-xs">
                      <MoeBadge color="primary" variant="flat">#{{ item.bgm_id }}</MoeBadge>
                      <MoeBadge v-if="item.rating > 0" color="warning" variant="flat">
                        {{ item.rating.toFixed(1) }}
                      </MoeBadge>
                      <MoeBadge v-if="item.episodes > 0" color="default">
                        {{ item.episodes }} 话
                      </MoeBadge>
                      <MoeBadge v-if="item.has_release" color="success" variant="flat">
                        有资源 ({{ item.rss_release_count }})
                      </MoeBadge>
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-1.5">
                    <MoeButton
                      size="sm"
                      color="primary"
                      variant="flat"
                      @click="emit('openAnibt', item.bgm_id)"
                    >
                      <Sparkles class="size-3" />
                      AniBT 订阅
                    </MoeButton>
                    <MoeButton
                      size="sm"
                      variant="bordered"
                      color="default"
                      @click="emit('searchMikan', item.title)"
                    >
                      <Search class="size-3" />
                      Mikan 搜索
                    </MoeButton>
                  </div>
                </div>
              </div>
            </div>
          </MoeCard>
        </div>
      </template>

      <template #seasonal>
        <div v-if="loadingSeasonal" class="flex justify-center py-12">
          <MoeSpinner label="正在加载 Bangumi.tv 当季放送表..." />
        </div>

        <MoeCard v-else-if="seasonalDays.length === 0">
          <MoeEmptyState
            title="未获取到放送表数据"
            description="请检查网络或 Bangumi.tv 接口配置后点击刷新重试。"
          />
        </MoeCard>

        <div v-else class="grid gap-4 pt-4">
          <MoeCard v-for="day in seasonalDays" :key="day.weekday" padding="md">
            <div class="mb-3 flex items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <h3 class="text-base font-semibold">{{ day.label || WEEKDAYS[day.weekday] }}</h3>
                <MoeBadge v-if="day.weekday === todayWeekday" color="primary">今天</MoeBadge>
              </div>
              <MoeBadge color="default" variant="flat">{{ day.items.length }} 部</MoeBadge>
            </div>

            <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              <div
                v-for="item in day.items"
                :key="item.id"
                class="flex gap-3 rounded-xl border border-line bg-surface p-2.5"
              >
                <img
                  v-if="item.poster_url"
                  :src="item.poster_url"
                  :alt="displaySubjectTitle(item)"
                  class="autobgm-poster-sm"
                  loading="lazy"
                />
                <div
                  v-else
                  class="autobgm-poster-sm flex items-center justify-center text-[10px] font-semibold text-muted"
                >
                  BGM
                </div>
                <div class="flex min-w-0 flex-1 flex-col justify-between gap-1.5">
                  <div class="min-w-0">
                    <p
                      class="truncate text-sm font-semibold"
                      :title="displaySubjectTitle(item)"
                    >
                      {{ displaySubjectTitle(item) }}
                    </p>
                    <p v-if="item.name_cn && item.name && item.name_cn !== item.name" class="truncate text-xs text-muted">
                      {{ item.name }}
                    </p>
                  </div>
                  <div class="flex flex-wrap items-center justify-between gap-1.5">
                    <div class="flex flex-wrap items-center gap-1 text-xs">
                      <MoeBadge color="primary" variant="flat">#{{ item.id }}</MoeBadge>
                      <MoeBadge v-if="item.date" color="default">{{ item.date }}</MoeBadge>
                    </div>
                    <MoeButton
                      size="sm"
                      variant="flat"
                      color="secondary"
                      @click="emit('searchMikan', displaySubjectTitle(item))"
                    >
                      <Search class="size-3" />
                      搜索订阅
                    </MoeButton>
                  </div>
                </div>
              </div>
            </div>
          </MoeCard>
        </div>
      </template>
    </MoeTabs>
  </div>
</template>
