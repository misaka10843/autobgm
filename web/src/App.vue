<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  MoePageFrame,
  MoeProvider,
  MoeSidebar,
  MoeThemePicker,
  MoeToast,
  MoeToastProvider,
  type MoeNavEntry,
  type MoeNavGroup,
} from '@moetopia/ui'
import { useToast } from './composables/useToast'
import AppLogo from './components/AppLogo.vue'
import DashboardView from './views/DashboardView.vue'
import NotificationCenter from './components/NotificationCenter.vue'
import SubscriptionsView from './views/SubscriptionsView.vue'
import CalendarView from './views/CalendarView.vue'
import HistoryLogsView from './views/HistoryLogsView.vue'
import LibraryRenamerView from './views/LibraryRenamerView.vue'
import SettingsView from './views/SettingsView.vue'

type ViewId = 'dashboard' | 'subscriptions' | 'calendar' | 'history' | 'library' | 'settings'

const VALID_VIEWS: ViewId[] = ['dashboard', 'subscriptions', 'calendar', 'history', 'library', 'settings']

const THEME_STORAGE_KEY = 'autobgm-theme-mode'

const themeMode = ref<'light' | 'dark' | 'system'>(loadInitialTheme())
const sidebarCollapsed = ref(false)
const activeView = ref<ViewId>(readHashView())
const pendingMikanQuery = ref('')
const pendingAnibtBgmId = ref(0)

const { toasts, dismiss } = useToast()

function loadInitialTheme(): 'light' | 'dark' | 'system' {
  const saved = window.localStorage.getItem(THEME_STORAGE_KEY)
  if (saved === 'light' || saved === 'dark' || saved === 'system') {
    return saved
  }
  return 'system'
}

function updateThemeMode(mode: 'light' | 'dark' | 'system') {
  themeMode.value = mode
  window.localStorage.setItem(THEME_STORAGE_KEY, mode)
}

function readHashView(): ViewId {
  const raw = window.location.hash.replace(/^#\/?/, '')
  if (VALID_VIEWS.includes(raw as ViewId)) {
    return raw as ViewId
  }
  return 'dashboard'
}

const navItems: MoeNavEntry[] = [
  { id: 'dashboard', label: '概览', href: '#/dashboard', icon: 'home' },
  { id: 'subscriptions', label: '追番订阅', href: '#/subscriptions', icon: 'layers' },
  { id: 'calendar', label: '番剧日历', href: '#/calendar', icon: 'chart' },
  { id: 'history', label: '下载与日志', href: '#/history', icon: 'activity' },
  { id: 'library', label: '本地库整理', href: '#/library', icon: 'grid' },
  { id: 'settings', label: '系统设置', href: '#/settings', icon: 'settings' },
]

const sidebarGroups = computed<MoeNavGroup[]>(() => [
  {
    label: '追番管理',
    items: navItems.slice(0, 5),
  },
  {
    label: '系统',
    items: navItems.slice(5),
  },
])

function handleSearchMikanFromCalendar(title: string) {
  pendingMikanQuery.value = title
  activeView.value = 'subscriptions'
  window.location.hash = '#/subscriptions'
}

function handleOpenAnibtFromCalendar(bgmId: number) {
  pendingAnibtBgmId.value = bgmId
  activeView.value = 'subscriptions'
  window.location.hash = '#/subscriptions'
}

function goToSubscriptions() {
  activeView.value = 'subscriptions'
  window.location.hash = '#/subscriptions'
}

function handleNavigate(event: MouseEvent, item: MoeNavEntry) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
    return
  }
  event.preventDefault()
  if (VALID_VIEWS.includes(item.id as ViewId)) {
    activeView.value = item.id as ViewId
    window.location.hash = `#/${item.id}`
  }
}

function onHashChange() {
  activeView.value = readHashView()
}

onMounted(() => {
  window.addEventListener('hashchange', onHashChange)
})

onUnmounted(() => {
  window.removeEventListener('hashchange', onHashChange)
})
</script>

<template>
  <MoeProvider :mode="themeMode" locale="zh-CN">
    <MoeToastProvider :duration="4500" label="系统通知" viewport-label="系统通知">
      <MoePageFrame skip-label="跳转到主内容">
        <template #sidebar>
          <MoeSidebar
            v-model:collapsed="sidebarCollapsed"
            label="主导航"
            title="AutoBGM"
            :groups="sidebarGroups"
            :active="activeView"
            collapsible
            @navigate="handleNavigate"
          >
            <template #header>
              <div class="flex items-center gap-2.5">
                <AppLogo class="size-7 shrink-0" />
                <span class="truncate text-sm font-bold leading-tight">AutoBGM</span>
              </div>
            </template>

            <template #footer="{ collapsed }">
              <div
                class="flex gap-2"
                :class="collapsed ? 'flex-col items-center' : 'flex-col items-stretch'"
              >
                <NotificationCenter
                  :compact="collapsed"
                  @navigate-subscriptions="goToSubscriptions"
                />
                <div class="flex items-center" :class="collapsed ? 'justify-center' : 'justify-between px-1'">
                  <span v-if="!collapsed" class="text-xs text-muted">外观主题</span>
                  <MoeThemePicker
                    :model-value="themeMode"
                    label="切换外观主题"
                    light-label="浅色模式"
                    dark-label="深色模式"
                    system-label="跟随系统"
                    @update:model-value="updateThemeMode"
                  />
                </div>
              </div>
            </template>
          </MoeSidebar>
        </template>

        <DashboardView v-if="activeView === 'dashboard'" />
        <SubscriptionsView
          v-else-if="activeView === 'subscriptions'"
          :initial-mikan-query="pendingMikanQuery"
          :initial-anibt-bgm-id="pendingAnibtBgmId"
          @consumed-mikan-query="pendingMikanQuery = ''"
          @consumed-anibt-bgm-id="pendingAnibtBgmId = 0"
        />
        <CalendarView
          v-else-if="activeView === 'calendar'"
          @search-mikan="handleSearchMikanFromCalendar"
          @open-anibt="handleOpenAnibtFromCalendar"
        />
        <HistoryLogsView v-else-if="activeView === 'history'" />
        <LibraryRenamerView v-else-if="activeView === 'library'" />
        <SettingsView v-else-if="activeView === 'settings'" />
      </MoePageFrame>

      <MoeToast
        v-for="item in toasts"
        :key="item.id"
        v-model:open="item.open"
        :title="item.title"
        :description="item.description"
        :color="item.color"
        @update:open="(open) => { if (!open) dismiss(item.id) }"
      />
    </MoeToastProvider>
  </MoeProvider>
</template>
