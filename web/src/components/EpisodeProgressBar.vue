<script setup lang="ts">
import { computed } from 'vue'
import type { EpisodeProgress } from '../types'

const props = defineProps<{
  progress: EpisodeProgress
}>()

const downloadedSet = computed(() => new Set(props.progress.downloaded_episodes ?? []))
const downloadingSet = computed(() => new Set(props.progress.downloading_episodes ?? []))

const displayTotal = computed(() => {
  const total = props.progress.total_episodes || 0
  const maxEp = props.progress.max_episode || 0
  return Math.max(total, maxEp, 0)
})

const useSegments = computed(() => displayTotal.value > 0 && displayTotal.value <= 36)

const segments = computed(() => {
  const count = displayTotal.value
  const list: Array<{ ep: number; state: 'done' | 'downloading' | 'pending'; title: string }> = []
  for (let ep = 1; ep <= count; ep++) {
    if (downloadedSet.value.has(ep)) {
      list.push({ ep, state: 'done', title: `第 ${ep} 集：已下载` })
    } else if (downloadingSet.value.has(ep)) {
      list.push({ ep, state: 'downloading', title: `第 ${ep} 集：下载中` })
    } else {
      list.push({ ep, state: 'pending', title: `第 ${ep} 集：未下载` })
    }
  }
  return list
})

const donePercent = computed(() => {
  if (displayTotal.value <= 0) return 0
  return Math.min(100, (props.progress.downloaded_count / displayTotal.value) * 100)
})

const downloadingPercent = computed(() => {
  if (displayTotal.value <= 0) return 0
  const ing = props.progress.downloading_episodes?.length ?? 0
  return Math.min(100 - donePercent.value, (ing / displayTotal.value) * 100)
})

const isComplete = computed(() => {
  return (
    props.progress.total_episodes > 0 &&
    props.progress.downloaded_count >= props.progress.total_episodes
  )
})
</script>

<template>
  <div v-if="displayTotal > 0 || progress.downloaded_count > 0" class="grid min-w-0 gap-1.5">
    <div class="flex min-w-0 items-center justify-between gap-2 text-[11px] tabular-nums">
      <div class="flex min-w-0 items-center gap-1.5 truncate">
        <span class="text-muted">
          {{ progress.max_episode > 0 ? `已下至 E${progress.max_episode}` : '暂未下载' }}
        </span>
        <span v-if="progress.downloading_episodes?.length" class="text-primary">
          ↓{{ progress.downloading_episodes.length }}
        </span>
      </div>

      <div class="flex shrink-0 items-center gap-1.5 whitespace-nowrap">
        <template v-if="progress.total_episodes > 0">
          <span class="font-semibold" :class="isComplete ? 'text-emerald-500' : 'text-foreground'">
            {{ progress.downloaded_count }} / {{ progress.total_episodes }}
          </span>
          <span v-if="isComplete" class="text-emerald-500">已集齐</span>
          <span v-else class="text-muted">剩 {{ progress.remaining_count }} 集</span>
        </template>
        <template v-else>
          <span class="font-semibold text-foreground">已下 {{ progress.downloaded_count }} 集</span>
        </template>
      </div>
    </div>

    <div v-if="useSegments" class="flex w-full min-w-0 items-center gap-[3px]">
      <span
        v-for="seg in segments"
        :key="seg.ep"
        :title="seg.title"
        class="h-2 min-w-0 flex-1 rounded-full transition-colors"
        :class="
          seg.state === 'done'
            ? 'bg-emerald-400'
            : seg.state === 'downloading'
              ? 'bg-primary/80 animate-pulse'
              : 'bg-line/70'
        "
      />
    </div>
    <div v-else class="flex h-2 w-full min-w-0 overflow-hidden rounded-full bg-line/70">
      <div class="h-full bg-emerald-400 transition-all" :style="{ width: `${donePercent}%` }" />
      <div
        class="h-full bg-primary/80 transition-all"
        :style="{ width: `${downloadingPercent}%` }"
      />
    </div>
  </div>
</template>
