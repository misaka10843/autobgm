<script setup lang="ts">
import { onMounted, ref } from 'vue'
import {
  MoeButton,
  MoeCard,
  MoeCheckboxGroup,
  MoeInput,
  MoePageHeading,
  MoePasswordInput,
  MoeSelect,
  MoeStatusIndicator,
  MoeSwitch,
  MoeTextarea,
  type MoeOption,
} from '@moetopia/ui'
import { Save, Plug, Send, RefreshCw } from '@lucide/vue'
import { api } from '../api'
import { useToast } from '../composables/useToast'
import type { Config } from '../types'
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
    download_path: '/downloads/autobgm',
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

const methodOptions: MoeOption[] = [
  { value: 'POST', label: 'POST' },
  { value: 'GET', label: 'GET' },
]

const eventOptions: MoeOption[] = [
  { value: 'download', label: '新种子推送 (download)' },
  { value: 'rename', label: '整理重命名完成 (rename)' },
  { value: 'error', label: '任务异常 (error)' },
]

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
</script>

<template>
  <div class="grid gap-6">
    <MoePageHeading
      title="系统设置"
      description="配置 qBittorrent、重命名规则、Mikan 与 Bangumi 数据源、定时任务及 Webhook 通知。"
    >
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
      <MoeCard title="qBittorrent 下载器" description="配置 WebUI 地址、凭据及容器/宿主机路径映射" layout="form">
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
              label="qB 下载路径"
              placeholder="/downloads/autobgm"
              description="qBittorrent 视角的下载目录"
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
      <MoeCard title="重命名设置" description="遵循 Jellyfin 命名规范并保留 qBittorrent 做种" layout="form">
        <div class="grid gap-4">
          <MoeInput
            v-model="config.rename.template"
            label="文件名模板 (Go template)"
            placeholder='S{{printf "%02d" .Season}}E{{printf "%02d" .Episode}}'
            description="可用字段：.Title, .Year, .Season, .Episode, .Group, .Ext"
          />
          <MoeSwitch
            v-model="config.rename.include_subtitles"
            label="同步重命名外挂字幕"
            description="自动匹配并重命名同集 .ass / .srt / .ssa 等字幕文件"
          />
        </div>
      </MoeCard>

      <!-- Mikan & Bangumi -->
      <MoeCard title="Mikan 与 Bangumi" description="配置 Mikan 镜像域名、代理及 Bangumi.tv API" layout="form">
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
            <MoePasswordInput
              v-model="config.bangumi.access_token"
              label="Bangumi Access Token（可选）"
              description="提供后可提升 API 速率限制并访问 NSFW 条目"
            />
          </div>
        </div>
      </MoeCard>

      <!-- AniBT Open API -->
      <MoeCard title="AniBT Open API" description="配置 AniBT 开放 API 地址与可选代理" layout="form">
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
            description="留空则复用 Mikan 代理"
          />
        </div>
      </MoeCard>

      <!-- Scheduler -->
      <MoeCard title="定时任务 (Cron)" description="使用标准 5 位 Cron 表达式控制后台轮询频率" layout="form">
        <div class="grid gap-4 md:grid-cols-2">
          <MoeInput
            v-model="config.scheduler.rss_cron"
            label="RSS 同步周期"
            placeholder="*/15 * * * *"
            description="例如每 15 分钟：*/15 * * * *"
          />
          <MoeInput
            v-model="config.scheduler.rename_cron"
            label="重命名轮询周期"
            placeholder="*/1 * * * *"
            description="例如每 1 分钟：*/1 * * * *"
          />
        </div>
      </MoeCard>

      <!-- Webhook Notifier -->
      <MoeCard title="Webhook 通知" description="在下载、重命名完成或发生错误时发送 HTTP 通知" layout="form">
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
            <MoeTextarea
              v-model="config.notifier.body_template"
              label="请求体模板 (Go template)"
              :rows="4"
              description="可用字段：.Event, .Title, .Message"
            />
          </div>

          <div class="flex flex-wrap items-center justify-between gap-3 pt-1">
            <MoeButton variant="flat" color="secondary" :loading="testingWebhook" @click="testWebhook">
              <Send class="size-4" />
              发送测试通知
            </MoeButton>
            <MoeButton color="primary" :loading="saving" @click="saveConfig">
              <Save class="size-4" />
              保存全部设置
            </MoeButton>
          </div>
        </div>
      </MoeCard>
    </div>
  </div>
</template>
