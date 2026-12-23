<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { MoeBadge, MoeButton, MoeDialog, MoeEmptyState } from '@moetopia/ui'
import { Bell, Check, CheckCheck, ExternalLink, Trash2 } from '@lucide/vue'
import { api } from '../api'
import { useToast } from '../composables/useToast'
import type { NotificationItem } from '../types'
import { errorMessage, formatTime } from '../utils/format'

const props = withDefaults(defineProps<{ compact?: boolean }>(), {
  compact: false,
})

const emit = defineEmits<{
  'navigate-subscriptions': []
}>()

const toast = useToast()

const open = ref(false)
const loading = ref(false)
const unreadOnly = ref(false)
const items = ref<NotificationItem[]>([])
const unreadCount = ref(0)

let pollTimer: number | undefined

const badgeText = computed(() => {
  if (unreadCount.value <= 0) return ''
  return unreadCount.value > 99 ? '99+' : String(unreadCount.value)
})

function levelColor(level: string) {
  switch (level) {
    case 'error':
      return 'danger'
    case 'warning':
      return 'warning'
    case 'success':
      return 'success'
    default:
      return 'info'
  }
}

function categoryLabel(category: string) {
  switch (category) {
    case 'stale':
      return '源停更'
    case 'error':
      return '异常'
    default:
      return '系统'
  }
}

async function fetchNotifications(silent = false) {
  if (!silent) loading.value = true
  try {
    const res = await api.listNotifications(unreadOnly.value)
    items.value = res.items ?? []
    unreadCount.value = res.unread_count ?? 0
  } catch (err) {
    if (!silent) {
      toast.error('加载通知失败', errorMessage(err))
    }
  } finally {
    if (!silent) loading.value = false
  }
}

function openCenter() {
  open.value = true
  void fetchNotifications()
}

function setFilter(onlyUnread: boolean) {
  if (unreadOnly.value === onlyUnread) return
  unreadOnly.value = onlyUnread
  void fetchNotifications()
}

async function markRead(item: NotificationItem) {
  if (item.read) return
  try {
    await api.markNotificationRead(item.id)
    item.read = true
    unreadCount.value = Math.max(0, unreadCount.value - 1)
    if (unreadOnly.value) {
      items.value = items.value.filter((i) => i.id !== item.id)
    }
  } catch (err) {
    toast.error('标记已读失败', errorMessage(err))
  }
}

async function markAllRead() {
  try {
    await api.markAllNotificationsRead()
    unreadCount.value = 0
    if (unreadOnly.value) {
      items.value = []
    } else {
      items.value = items.value.map((i) => ({ ...i, read: true }))
    }
  } catch (err) {
    toast.error('全部已读失败', errorMessage(err))
  }
}

async function removeItem(item: NotificationItem) {
  try {
    await api.deleteNotification(item.id)
    items.value = items.value.filter((i) => i.id !== item.id)
    if (!item.read) {
      unreadCount.value = Math.max(0, unreadCount.value - 1)
    }
  } catch (err) {
    toast.error('删除通知失败', errorMessage(err))
  }
}

async function clearRead() {
  try {
    await api.clearNotifications(false)
    await fetchNotifications()
    toast.success('已清空已读通知')
  } catch (err) {
    toast.error('清空已读失败', errorMessage(err))
  }
}

function goToSubscriptions(item: NotificationItem) {
  if (!item.read) {
    void markRead(item)
  }
  open.value = false
  emit('navigate-subscriptions')
}

onMounted(() => {
  void fetchNotifications(true)
  pollTimer = window.setInterval(() => {
    void fetchNotifications(true)
  }, 60_000)
})

onUnmounted(() => {
  if (pollTimer !== undefined) {
    window.clearInterval(pollTimer)
  }
})
</script>

<template>
  <div class="relative inline-flex" :class="props.compact ? '' : 'w-full'">
    <MoeButton
      v-if="props.compact"
      icon-only
      variant="light"
      color="default"
      aria-label="通知中心"
      @click="openCenter"
    >
      <Bell class="size-4" />
    </MoeButton>
    <MoeButton
      v-else
      variant="light"
      color="default"
      class="w-full justify-start"
      @click="openCenter"
    >
      <Bell class="size-4 shrink-0" />
      <span class="truncate">通知中心</span>
      <span
        v-if="badgeText"
        class="ml-auto flex h-5 min-w-5 items-center justify-center rounded-full bg-danger px-1.5 text-[11px] font-semibold leading-none text-white"
      >
        {{ badgeText }}
      </span>
    </MoeButton>
    <span
      v-if="props.compact && badgeText"
      class="pointer-events-none absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-danger px-1 text-[10px] font-bold leading-none text-white"
    >
      {{ badgeText }}
    </span>
  </div>

  <MoeDialog
    v-model:open="open"
    title="通知中心"
    close-label="关闭"
    :show-close-action="false"
    size="lg"
  >
    <div class="grid gap-3">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line pb-3">
        <div class="flex items-center gap-1.5">
          <MoeButton
            size="sm"
            :variant="!unreadOnly ? 'solid' : 'bordered'"
            :color="!unreadOnly ? 'primary' : 'default'"
            @click="setFilter(false)"
          >
            全部
          </MoeButton>
          <MoeButton
            size="sm"
            :variant="unreadOnly ? 'solid' : 'bordered'"
            :color="unreadOnly ? 'primary' : 'default'"
            @click="setFilter(true)"
          >
            仅未读 ({{ unreadCount }})
          </MoeButton>
        </div>

        <div class="flex items-center gap-1.5">
          <MoeButton
            size="sm"
            variant="flat"
            color="secondary"
            :disabled="unreadCount === 0"
            @click="markAllRead"
          >
            <CheckCheck class="size-4" />
            全部已读
          </MoeButton>
          <MoeButton size="sm" variant="light" color="default" @click="clearRead">
            <Trash2 class="size-4" />
            清空已读
          </MoeButton>
        </div>
      </div>

      <div v-if="!loading && items.length === 0" class="py-6">
        <MoeEmptyState
          :title="unreadOnly ? '暂无未读通知' : '暂无通知'"
          description="源疑似停更、RSS 同步失败或 qBittorrent 下载异常都会记录在这里。"
          icon="inbox"
        />
      </div>

      <div v-else class="grid max-h-[55vh] gap-2 overflow-y-auto pr-1">
        <div
          v-for="item in items"
          :key="item.id"
          class="flex items-start gap-3 rounded-lg border border-line p-3 transition-colors"
          :class="item.read ? 'opacity-70' : 'bg-surface-raised'"
        >
          <span
            class="mt-1.5 size-2 shrink-0 rounded-full"
            :class="item.read ? 'bg-transparent' : 'bg-primary'"
          />

          <div class="min-w-0 flex-1 grid gap-1">
            <div class="flex flex-wrap items-center gap-1.5">
              <MoeBadge :color="levelColor(item.level)" variant="flat">
                {{ categoryLabel(item.category) }}
              </MoeBadge>
              <span class="text-sm font-semibold">{{ item.title }}</span>
              <span class="ml-auto text-[11px] text-muted">{{ formatTime(item.created_at) }}</span>
            </div>
            <p v-if="item.message" class="break-words text-xs leading-5 text-muted">
              {{ item.message }}
            </p>
            <div class="flex flex-wrap items-center gap-1.5 pt-1">
              <MoeButton
                v-if="item.subscription_id > 0"
                size="sm"
                variant="light"
                color="primary"
                @click="goToSubscriptions(item)"
              >
                <ExternalLink class="size-3.5" />
                查看订阅
              </MoeButton>
              <MoeButton
                v-if="!item.read"
                size="sm"
                variant="light"
                color="default"
                @click="markRead(item)"
              >
                <Check class="size-3.5" />
                标记已读
              </MoeButton>
              <MoeButton
                size="sm"
                icon-only
                variant="light"
                color="danger"
                aria-label="删除通知"
                @click="removeItem(item)"
              >
                <Trash2 class="size-3.5" />
              </MoeButton>
            </div>
          </div>
        </div>
      </div>
    </div>
  </MoeDialog>
</template>
