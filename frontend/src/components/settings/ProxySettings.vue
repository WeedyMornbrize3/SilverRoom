<!-- frontend/src/components/settings/ProxySettings.vue
     设置页「网络」区块：代理模式（系统默认 / 直接连接 / 手动配置）、手动主机与端口、绕过列表、测试与保存。
     保存立即生效并写入 app_settings 的 network.proxy；后端代理实现见 internal/service/getMeta/http_proxy.go。 -->
<template>
  <div class="proxy-settings flex flex-col gap-3">
    <div class="flex items-center gap-3 flex-wrap">
      <n-radio-group
        :value="mode"
        size="small"
        name="proxy-mode"
        aria-label="代理模式"
        :disabled="saving"
        @update:value="onModeChange"
      >
        <n-radio-button value="system">系统默认</n-radio-button>
        <n-radio-button value="direct">直接连接</n-radio-button>
        <n-radio-button value="manual">手动配置</n-radio-button>
      </n-radio-group>
      <span class="text-xs text-tertiary">{{ modeHint }}</span>
    </div>

    <div v-if="mode === 'manual'" class="flex flex-col gap-2.5">
      <div class="flex items-center gap-2 flex-wrap">
        <n-select
          v-model:value="protocol"
          size="small"
          class="w-[104px]"
          :options="PROTOCOL_OPTIONS"
          :disabled="saving"
          aria-label="代理协议"
        />
        <n-input
          v-model:value="host"
          size="small"
          class="flex-1 min-w-[150px]"
          placeholder="主机，如 127.0.0.1"
          :disabled="saving"
          aria-label="代理主机"
        />
        <span class="text-tertiary">:</span>
        <n-input
          v-model:value="port"
          size="small"
          class="w-[96px]"
          placeholder="端口"
          :disabled="saving"
          aria-label="代理端口"
        />
      </div>
      <n-input
        v-model:value="bypass"
        size="small"
        type="textarea"
        :autosize="{ minRows: 1, maxRows: 3 }"
        placeholder="绕过列表（分号 / 逗号 / 换行分隔），默认 localhost;127.0.0.1;::1"
        :disabled="saving"
        aria-label="绕过列表"
      />
    </div>

    <div class="flex items-center gap-2 flex-wrap">
      <n-button size="small" type="primary" :loading="saving" :disabled="loading" @click="save">
        保存并应用
      </n-button>
      <n-button size="small" :loading="testing" :disabled="saving || loading" @click="test">
        测试代理
      </n-button>
      <span
        v-if="testResult"
        class="text-xs"
        :class="testResult.ok ? 'text-success' : 'text-danger'"
      >
        {{ testResult.message }}
      </span>
    </div>

    <p class="m-0 text-xs text-tertiary leading-relaxed">
      保存后立即生效：所有后端外部网络请求（数据源搜索 / 详情 / 补源 / 换源、封面与图片缓存、OAuth 授权）都使用这里的设置；
      代理请求失败会自动改直连重试一次并写入日志。手动配置不需要用户名密码；绕过列表里的主机始终直连。
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NButton, NInput, NRadioButton, NRadioGroup, NSelect } from 'naive-ui'
import { settingsApi } from '../../services/settingsService'
import type { ProxyConfig, ProxyTestResult } from '../../services/settingsService'
import { toMessage } from '../../utils/metaFormat'
import { toastError, toastSuccess } from '../../utils/toast'
import { logError, logInfo } from '../../utils/log'

const PROTOCOL_OPTIONS = [
  { label: 'HTTP', value: 'http' },
  { label: 'HTTPS', value: 'https' },
  { label: 'SOCKS5', value: 'socks5' },
]

type ProxyMode = 'system' | 'direct' | 'manual'

const loading = ref(false)
const saving = ref(false)
const testing = ref(false)
const mode = ref<ProxyMode>('system')
const protocol = ref('http')
const host = ref('127.0.0.1')
const port = ref('7890')
const bypass = ref('localhost;127.0.0.1;::1')
const testResult = ref<ProxyTestResult | null>(null)

const modeHint = computed(() => {
  if (mode.value === 'direct') return '忽略系统代理，所有请求直连'
  if (mode.value === 'manual') return '使用下面填写的代理服务器'
  return '跟随 Windows 系统代理 / 环境变量（未开启则直连）'
})

function draftConfig(): ProxyConfig {
  return {
    mode: mode.value,
    protocol: protocol.value,
    host: host.value.trim(),
    port: port.value.trim(),
    bypass: bypass.value,
  }
}

function applyConfig(cfg: ProxyConfig) {
  mode.value = (cfg.mode === 'direct' || cfg.mode === 'manual' ? cfg.mode : 'system') as ProxyMode
  protocol.value = cfg.protocol || 'http'
  host.value = cfg.host || '127.0.0.1'
  port.value = cfg.port || '7890'
  bypass.value = cfg.bypass ?? 'localhost;127.0.0.1;::1'
}

function onModeChange(value: string | number | boolean) {
  mode.value = value === 'direct' || value === 'manual' ? value : 'system'
  testResult.value = null
}

async function load() {
  loading.value = true
  try {
    applyConfig(await settingsApi.getProxyConfig())
  } catch (err) {
    logError('settings', err, '读取代理设置失败')
    toastError('读取代理设置失败', { description: toMessage(err) })
  } finally {
    loading.value = false
  }
}

async function save() {
  if (saving.value) return
  saving.value = true
  testResult.value = null
  try {
    const saved = await settingsApi.setProxyConfig(draftConfig())
    applyConfig(saved)
    toastSuccess('代理设置已保存并生效')
    logInfo('settings', `保存代理设置: ${saved.mode} ${saved.mode === 'manual' ? `${saved.protocol}://${saved.host}:${saved.port}` : ''}`)
  } catch (err) {
    logError('settings', err, '保存代理设置失败')
    toastError('保存代理设置失败', { description: toMessage(err) })
  } finally {
    saving.value = false
  }
}

async function test() {
  if (testing.value) return
  testing.value = true
  testResult.value = null
  try {
    const result = await settingsApi.testProxyConfig(draftConfig())
    testResult.value = result
    if (result.ok) {
      toastSuccess('代理连接成功', { description: result.message })
    } else {
      toastError('代理连接失败', { description: result.message })
    }
  } catch (err) {
    logError('settings', err, '测试代理失败')
    testResult.value = { ok: false, message: toMessage(err), latencyMs: 0 }
    toastError('测试代理失败', { description: toMessage(err) })
  } finally {
    testing.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.proxy-settings {
  width: 100%;
}
</style>
