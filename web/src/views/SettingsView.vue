<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  MoeButton,
  MoeCard,
  MoeCheckboxGroup,
  MoeInput,
  MoeNumberInput,
  MoePageHeading,
  MoePasswordInput,
  MoeSelect,
  MoeStatusIndicator,
  MoeSwitch,
  MoeTextarea,
  type MoeOption,
} from '@moetopia/ui'
import { Save, Plug, Send, RefreshCw, ExternalLink, RotateCcw } from '@lucide/vue'
import { api } from '../api'
import { useToast } from '../composables/useToast'
import type { Config, ConfigPreviewResponse } from '../types'
import { errorMessage } from '../utils/format'

const toast = useToast()

const loading = ref(true)
const saving = ref(false)
const testingQb = ref(false)
const testingWebhook = ref(false)
const qbTestStatus = ref<{ state: 'positive' | 'negative' | 'pending'; label: string } | null>(null)

const config = ref<Config>({
  server: { host: '0.0.0.0', port: 8080 },
  database: { path: './data/autobgm.db' },
  qbittorrent: {
    host: 'http://127.0.0.1:8081',
    username: 'admin',
    password: '',
    category: 'autobgm',
    download_path: '',
    media_path: '/media/Anime',
    local_media_path: './media/Anime',
  },
  rename: {
    template: 'S{{printf "%02d" .Season}}E{{printf "%02d" .Episode}}',
    include_subtitles: true,
  },
  mikan: {
    hosts: ['https://mikanani.me', 'https://mikanime.tv'],
    proxy: '',
  },
  anibt: {
    base_url: 'https://anibt.net',
    proxy: '',
  },
  bangumi: {
    base_url: 'https://api.bgm.tv',
    access_token: '',
  },
  scheduler: {
    rss_cron: '*/15 * * * *',
    rename_cron: '*/1 * * * *',
    stale_days: 21,
  },
  notifier: {
    enabled: false,
    method: 'POST',
    url: '',
    headers: { 'Content-Type': 'application/json' },
    body_template: '{"event":"{{.Event}}","title":"{{.Title}}","message":"{{.Message}}"}',
    events: ['download', 'rename', 'error'],
  },
})

const mikanHostsText = ref('')
const notifierHeadersText = ref('{}')
const headersError = ref('')
const savedSnapshot = ref('')
const preview = ref<ConfigPreviewResponse | null>(null)
let previewTimer: number | undefined

function serializeDraft(): string {
  return JSON.stringify({
    config: config.value,
    mikanHostsText: mikanHostsText.value,
    notifierHeadersText: notifierHeadersText.value,
  })
}

const isDirty = computed(() => savedSnapshot.value !== '' && serializeDraft() !== savedSnapshot.value)

function captureSnapshot() {
  savedSnapshot.value = serializeDraft()
}

function restoreSnapshot() {
  if (!savedSnapshot.value) return
  try {
    const parsed = JSON.parse(savedSnapshot.value) as {
      config: Config
      mikanHostsText: string
      notifierHeadersText: string
    }
    config.value = parsed.config
    mikanHostsText.value = parsed.mikanHostsText
    notifierHeadersText.value = parsed.notifierHeadersText
    headersError.value = ''
    schedulePreview()
  } catch {
    void loadConfig()
  }
}

async function refreshPreview() {
  try {
    preview.value = await api.previewConfig({
      rename_template: config.value.rename.template,
      rss_cron: config.value.scheduler.rss_cron,
      rename_cron: config.value.scheduler.rename_cron,
      webhook_body_template: config.value.notifier.body_template,
    })
  } catch {
    // ignore transient preview errors while typing
  }
}

function schedulePreview() {
  if (previewTimer !== undefined) {
    window.clearTimeout(previewTimer)
  }
  previewTimer = window.setTimeout(() => {
    void refreshPreview()
  }, 250)
}

watch(
  () => [
    config.value.rename.template,
    config.value.scheduler.rss_cron,
    config.value.scheduler.rename_cron,
    config.value.notifier.body_template,
  ],
  () => {
    if (!loading.value) schedulePreview()
  },
)

const methodOptions: MoeOption[] = [
  { value: 'POST', label: 'POST' },
  { value: 'GET', label: 'GET' },
]

const eventOptions: MoeOption[] = [
  { value: 'download', label: '新种子推送 (download)' },
  { value: 'rename', label: '整理重命名完成 (rename)' },
  { value: 'stale', label: '源疑似停更 (stale)' },
  { value: 'error', label: '任务异常 (error)' },
]

const rssCronPresets = [
  { label: '每 10 分钟', value: '*/10 * * * *' },
  { label: '每 15 分钟', value: '*/15 * * * *' },
  { label: '每 30 分钟', value: '*/30 * * * *' },
  { label: '每小时', value: '0 * * * *' },
]

const renameCronPresets = [
  { label: '每分钟', value: '*/1 * * * *' },
  { label: '每 2 分钟', value: '*/2 * * * *' },
  { label: '每 5 分钟', value: '*/5 * * * *' },
  { label: '每 10 分钟', value: '*/10 * * * *' },
]

function crontabGuruUrl(expr: string) {
  const cleaned = expr.trim()
  if (!cleaned) return 'https://crontab.guru/'
  return `https://crontab.guru/#${cleaned.replace(/\s+/g, '_')}`
}

function syncTextFieldsFromConfig(cfg: Config) {
  mikanHostsText.value = (cfg.mikan.hosts ?? []).join('\n')
  notifierHeadersText.value = JSON.stringify(cfg.notifier.headers ?? {}, null, 2)
  headersError.value = ''
}

function parseHeaders(): Record<string, string> | null {
  const raw = notifierHeadersText.value.trim()
  if (!raw) {
    headersError.value = ''
    return {}
  }
  try {
    const parsed = JSON.parse(raw)
    if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
      headersError.value = 'Headers 必须是 JSON 对象，例如 {"Content-Type": "application/json"}'
      return null
    }
    const result: Record<string, string> = {}
    for (const [k, v] of Object.entries(parsed)) {
      result[k] = String(v)
    }
    headersError.value = ''
    return result
  } catch {
    headersError.value = 'JSON 格式无效，请检查引号与逗号'
    return null
  }
}

function buildPayload(): Config | null {
  const headers = parseHeaders()
  if (!headers) return null
  const hosts = mikanHostsText.value
    .split(/[\n,]/)
    .map((h) => h.trim())
    .filter(Boolean)

  return {
    ...config.value,
    mikan: {
      ...config.value.mikan,
      hosts,
    },
    notifier: {
      ...config.value.notifier,
      headers,
      events: config.value.notifier.events ?? [],
    },
  }
}

async function loadConfig() {
  loading.value = true
  try {
    const data = await api.getConfig()
    config.value = {
      ...config.value,
      ...data,
      qbittorrent: { ...config.value.qbittorrent, ...data.qbittorrent },
      rename: { ...config.value.rename, ...data.rename },
      mikan: { ...config.value.mikan, ...data.mikan, hosts: data.mikan?.hosts ?? [] },
      anibt: { ...config.value.anibt, ...data.anibt },
      bangumi: { ...config.value.bangumi, ...data.bangumi },
      scheduler: { ...config.value.scheduler, ...data.scheduler },
      notifier: {
        ...config.value.notifier,
        ...data.notifier,
        headers: data.notifier?.headers ?? {},
        events: data.notifier?.events ?? [],
      },
    }
    syncTextFieldsFromConfig(config.value)
    captureSnapshot()
    void refreshPreview()
  } catch (err) {
    toast.error('加载系统配置失败', errorMessage(err))
  } finally {
    loading.value = false
  }
}

async function saveConfig() {
  const payload = buildPayload()
  if (!payload) {
    toast.warning('请修正表单中的格式错误后再保存')
    return
  }
  saving.value = true
  try {
    const updated = await api.updateConfig(payload)
    config.value = updated
    syncTextFieldsFromConfig(updated)
    captureSnapshot()
    toast.success('系统配置已保存')
  } catch (err) {
    toast.error('保存配置失败', errorMessage(err))
  } finally {
    saving.value = false
  }
}

async function testQbConnection() {
  testingQb.value = true
  try {
    const res = await api.getHealth()
    if (res.qbittorrent.connected) {
      qbTestStatus.value = { state: 'positive', label: '连接成功' }
      toast.success('qBittorrent 连接正常')
    } else {
      qbTestStatus.value = { state: 'negative', label: res.qbittorrent.error || '连接失败' }
      toast.error('qBittorrent 连接失败', res.qbittorrent.error)
    }
  } catch (err) {
    qbTestStatus.value = { state: 'negative', label: errorMessage(err) }
    toast.error('测试连接失败', errorMessage(err))
  } finally {
    testingQb.value = false
  }
}

async function testWebhook() {
  const payload = buildPayload()
  if (!payload) {
    toast.warning('请修正 Webhook Headers JSON 格式')
    return
  }
  if (!payload.notifier.url.trim()) {
    toast.warning('请先填写 Webhook URL')
    return
  }
  testingWebhook.value = true
  try {
    const res = await api.testNotifier(payload.notifier)
    if (res.error) {
      toast.error('测试通知发送失败', res.error)
    } else {
      toast.success('测试通知已发送')
    }
  } catch (err) {
    toast.error('测试通知发送失败', errorMessage(err))
  } finally {
    testingWebhook.value = false
  }
}

onMounted(loadConfig)

onUnmounted(() => {
  if (previewTimer !== undefined) {
    window.clearTimeout(previewTimer)
  }
})
</script>

<template>
  <div class="grid gap-6 pb-20">
    <MoePageHeading title="系统设置">
      <template #actions>
        <MoeButton variant="bordered" color="default" :loading="loading" @click="loadConfig">
          <RefreshCw class="size-4" />
          重新加载
        </MoeButton>
        <MoeButton color="primary" :loading="saving" @click="saveConfig">
          <Save class="size-4" />
          保存设置
        </MoeButton>
      </template>
    </MoePageHeading>

    <div class="grid gap-6">
      <!-- qBittorrent -->
      <MoeCard title="qBittorrent 下载器" layout="form">
        <div class="grid gap-4">
          <div class="grid gap-4 md:grid-cols-2">
            <MoeInput
              v-model="config.qbittorrent.host"
              label="WebUI 地址"
              placeholder="http://127.0.0.1:8081"
            />
            <MoeInput
              v-model="config.qbittorrent.category"
              label="种子分类 (Category)"
              placeholder="autobgm"
            />
          </div>

          <div class="grid gap-4 md:grid-cols-2">
            <MoeInput v-model="config.qbittorrent.username" label="用户名" autocomplete="username" />
            <MoePasswordInput
              v-model="config.qbittorrent.password"
              label="密码"
              autocomplete="current-password"
            />
          </div>

          <div class="grid gap-4 md:grid-cols-3">
            <MoeInput
              v-model="config.qbittorrent.download_path"
              label="qB 临时下载路径（可选）"
              placeholder="留空则直接下载到媒体库对应番剧目录"
              description="留空可免跨盘拷贝（建议在 qB 开启 .!qB 未完成后缀）；填写则先下到此目录，完成后再移动"
            />
            <MoeInput
              v-model="config.qbittorrent.media_path"
              label="qB 媒体库路径"
              placeholder="/media/Anime"
              description="保种移动后的目标媒体目录"
            />
            <MoeInput
              v-model="config.qbittorrent.local_media_path"
              label="本地媒体库路径"
              placeholder="./media/Anime"
              description="AutoBGM 写入 tvshow.nfo 与本地整理的目录"
            />
          </div>

          <div class="flex flex-wrap items-center gap-3 pt-1">
            <MoeButton variant="flat" color="secondary" :loading="testingQb" @click="testQbConnection">
              <Plug class="size-4" />
              测试连接
            </MoeButton>
            <MoeStatusIndicator
              v-if="qbTestStatus"
              :state="qbTestStatus.state"
              :label="qbTestStatus.label"
            />
          </div>
        </div>
      </MoeCard>

      <!-- Rename -->
      <MoeCard title="下载完成自动整理（保种重命名）" layout="form">
        <div class="grid gap-4">
          <p class="text-xs text-muted">
            种子在 qBittorrent 下载完成后，自动通过 qB 原地重命名为 Jellyfin 规范文件名（保留做种）并写入 tvshow.nfo。
          </p>
          <div class="grid gap-1.5">
            <MoeInput
              v-model="config.rename.template"
              label="文件名模板 (Go template)"
              placeholder='S{{printf "%02d" .Season}}E{{printf "%02d" .Episode}}'
              description="可用字段：.Title, .Season, .Episode, .EpStr, .Group"
            />
            <p v-if="preview?.rename_error" class="text-xs text-danger">
              模板错误：{{ preview.rename_error }}
            </p>
            <p v-else-if="preview?.rename_preview" class="text-xs text-muted">
              预览：<span class="font-medium text-foreground autobgm-mono">{{ preview.rename_preview }}</span>
            </p>
          </div>
          <MoeSwitch
            v-model="config.rename.include_subtitles"
            label="同步重命名外挂字幕"
            description="自动匹配并重命名同集 .ass / .srt / .ssa 等字幕文件"
          />
        </div>
      </MoeCard>

      <!-- Mikan & Bangumi -->
      <MoeCard title="Mikan 与 Bangumi" layout="form">
        <div class="grid gap-4">
          <div class="grid gap-4 md:grid-cols-2">
            <MoeTextarea
              v-model="mikanHostsText"
              label="Mikan 站点域名（每行一个）"
              :rows="3"
              description="按顺序尝试连接，支持填写自定义反代域名"
            />
            <MoeInput
              v-model="config.mikan.proxy"
              label="HTTP / SOCKS5 代理（可选）"
              placeholder="http://127.0.0.1:7890"
              description="用于请求 Mikan、RSS 与 Bangumi API"
            />
          </div>

          <div class="grid gap-4 md:grid-cols-2">
            <MoeInput
              v-model="config.bangumi.base_url"
              label="Bangumi API 地址"
              placeholder="https://api.bgm.tv"
            />
            <div class="grid gap-1.5">
              <MoePasswordInput
                v-model="config.bangumi.access_token"
                label="Bangumi Access Token（可选）"
                description="提升速率限制并访问受限条目"
              />
              <a
                href="https://next.bgm.tv/demo/access-token"
                target="_blank"
                rel="noopener noreferrer"
                class="inline-flex w-fit items-center gap-1 text-xs font-medium text-primary hover:underline"
              >
                前往 next.bgm.tv 获取 Token
                <ExternalLink class="size-3" />
              </a>
            </div>
          </div>
        </div>
      </MoeCard>

      <!-- AniBT Open API -->
      <MoeCard title="AniBT Open API" layout="form">
        <div class="grid gap-4 md:grid-cols-2">
          <MoeInput
            v-model="config.anibt.base_url"
            label="AniBT API 地址"
            placeholder="https://anibt.net"
          />
          <MoeInput
            v-model="config.anibt.proxy"
            label="AniBT 代理（可选）"
            placeholder="留空则复用 Mikan 代理"
          />
        </div>
      </MoeCard>

      <!-- Scheduler -->
      <MoeCard title="定时任务 (Cron)" layout="form">
        <div class="grid gap-4 md:grid-cols-2">
          <div class="grid gap-2">
            <MoeInput
              v-model="config.scheduler.rss_cron"
              label="RSS 同步周期"
              placeholder="*/15 * * * *"
            />
            <div class="flex flex-wrap items-center gap-1.5">
              <button
                v-for="preset in rssCronPresets"
                :key="preset.value"
                type="button"
                class="rounded-md border px-2 py-0.5 text-[11px] transition-colors"
                :class="
                  config.scheduler.rss_cron.trim() === preset.value
                    ? 'border-primary bg-primary/10 text-primary font-medium'
                    : 'border-divider text-muted hover:text-foreground'
                "
                @click="config.scheduler.rss_cron = preset.value"
              >
                {{ preset.label }}
              </button>
              <a
                :href="crontabGuruUrl(config.scheduler.rss_cron)"
                target="_blank"
                rel="noopener noreferrer"
                class="inline-flex items-center gap-0.5 text-[11px] text-primary hover:underline ml-auto"
              >
                在 crontab.guru 中编写
                <ExternalLink class="size-3" />
              </a>
            </div>
            <p v-if="preview?.rss_cron_error" class="text-xs text-danger">
              表达式错误：{{ preview.rss_cron_error }}
            </p>
            <p v-else-if="preview?.rss_next_runs?.length" class="text-xs text-muted">
              下次运行：<span class="autobgm-mono">{{ preview.rss_next_runs.join(' · ') }}</span>
            </p>
          </div>
          <div class="grid gap-2">
            <MoeInput
              v-model="config.scheduler.rename_cron"
              label="完成整理与状态检查周期"
              placeholder="*/1 * * * *"
              description="定时检查 qB 已完成种子执行保种重命名，并同步 qB 下载异常状态"
            />
            <div class="flex flex-wrap items-center gap-1.5">
              <button
                v-for="preset in renameCronPresets"
                :key="preset.value"
                type="button"
                class="rounded-md border px-2 py-0.5 text-[11px] transition-colors"
                :class="
                  config.scheduler.rename_cron.trim() === preset.value
                    ? 'border-primary bg-primary/10 text-primary font-medium'
                    : 'border-divider text-muted hover:text-foreground'
                "
                @click="config.scheduler.rename_cron = preset.value"
              >
                {{ preset.label }}
              </button>
              <a
                :href="crontabGuruUrl(config.scheduler.rename_cron)"
                target="_blank"
                rel="noopener noreferrer"
                class="inline-flex items-center gap-0.5 text-[11px] text-primary hover:underline ml-auto"
              >
                在 crontab.guru 中编写
                <ExternalLink class="size-3" />
              </a>
            </div>
            <p v-if="preview?.rename_cron_error" class="text-xs text-danger">
              表达式错误：{{ preview.rename_cron_error }}
            </p>
            <p v-else-if="preview?.rename_next_runs?.length" class="text-xs text-muted">
              下次运行：<span class="autobgm-mono">{{ preview.rename_next_runs.join(' · ') }}</span>
            </p>
          </div>
          <div class="md:col-span-2 max-w-xs">
            <MoeNumberInput
              v-model="config.scheduler.stale_days"
              :min="0"
              :max="365"
              label="源停更提醒阈值（天）"
              description="订阅源超过该天数无新条目时发送站内通知与 Webhook，填 0 关闭，默认 21 天"
            />
          </div>
        </div>
      </MoeCard>

      <!-- Webhook Notifier -->
      <MoeCard title="Webhook 通知" layout="form">
        <div class="grid gap-4">
          <MoeSwitch
            v-model="config.notifier.enabled"
            label="启用 Webhook 通知"
          />

          <div class="grid gap-4 md:grid-cols-4">
            <MoeSelect
              v-model="config.notifier.method"
              label="请求方式"
              :options="methodOptions"
            />
            <div class="md:col-span-3">
              <MoeInput
                v-model="config.notifier.url"
                label="Webhook URL"
                placeholder="https://example.com/webhook"
              />
            </div>
          </div>

          <MoeCheckboxGroup
            v-model="config.notifier.events"
            label="触发事件"
            :options="eventOptions"
          />

          <div class="grid gap-4 md:grid-cols-2">
            <MoeTextarea
              v-model="notifierHeadersText"
              label="请求头 (JSON)"
              :rows="4"
              :error="headersError"
              description='例如：{"Content-Type": "application/json", "Authorization": "Bearer ..."}'
            />
            <div class="grid gap-1.5">
              <MoeTextarea
                v-model="config.notifier.body_template"
                label="请求体模板 (Go template)"
                :rows="4"
                description="可用字段：.Event, .Title, .Message, .Season, .Episode, .BangumiID, .Timestamp"
              />
              <p v-if="preview?.webhook_error" class="text-xs text-danger">
                模板错误：{{ preview.webhook_error }}
              </p>
              <pre
                v-else-if="preview?.webhook_preview"
                class="max-h-24 overflow-auto rounded-lg border border-line bg-surface-raised p-2 text-xs autobgm-mono"
              >{{ preview.webhook_preview }}</pre>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-3 pt-1">
            <MoeButton variant="flat" color="secondary" :loading="testingWebhook" @click="testWebhook">
              <Send class="size-4" />
              发送测试通知
            </MoeButton>
          </div>
        </div>
      </MoeCard>
    </div>

    <div
      v-if="isDirty"
      class="fixed bottom-5 right-6 z-40 flex items-center gap-3 rounded-2xl border border-line bg-surface/95 px-4 py-2.5 shadow-lg backdrop-blur"
    >
      <span class="text-xs font-medium text-muted">有未保存的更改</span>
      <MoeButton size="sm" variant="bordered" color="default" :disabled="saving" @click="restoreSnapshot">
        <RotateCcw class="size-3.5" />
        还原
      </MoeButton>
      <MoeButton size="sm" color="primary" :loading="saving" @click="saveConfig">
        <Save class="size-3.5" />
        保存设置
      </MoeButton>
    </div>
  </div>
</template>
