<!-- frontend/src/components/settings/LogSettings.vue
     设置页「日志」区块：启用开关、日志级别、保留策略、打开日志目录、清空日志。
     日志按天写入工作目录 logs/YYYY-MM-DD.log；后端实现见 internal/applog/applog.go 与 internal/service/log_service.go。 -->
<template>
  <div class="log-settings flex flex-col gap-3">
    <div class="flex items-center gap-4 flex-wrap">
      <label class="flex items-center gap-2 text-sm text-secondary cursor-pointer select-none">
        <n-switch
          v-model:value="enabled"
          size="small"
          :disabled="loading || saving"
          aria-label="启用日志"
          @update:value="save"
        />
        启用日志
      </label>

      <div class="flex items-center gap-2">
        <span class="text-sm text-secondary">级别</span>
        <n-select
          :value="level"
          size="small"
          class="w-[110px]"
          :options="LEVEL_OPTIONS"
          :disabled="loading || saving || !enabled"
          aria-label="日志级别"
          @update:value="onLevelChange"
        />
      </div>

      <div class="flex items-center gap-2">
        <span class="text-sm text-secondary">保留</span>
        <n-select
          :value="retention"
          size="small"
          class="w-[152px]"
          :options="RETENTION_OPTIONS"
          :disabled="loading || saving"
          aria-label="日志保留策略"
          @update:value="onRetentionChange"
        />
      </div>

    </div>

    <div class="flex items-center gap-2 flex-wrap">
      <n-button size="small" :disabled="loading" @click="openDir">
        <template #icon>
          <span class="i-lucide-folder-open icon-xs" aria-hidden="true" />
        </template>
        打开日志目录
      </n-button>
      <n-popconfirm
        positive-text="清空"
        negative-text="取消"
        :positive-button-props="{ type: 'error' }"
        @positive-click="clearLogs"
      >
        <template #trigger>
          <n-button size="small" quaternary type="error" :disabled="loading || clearing" :loading="clearing">
            <template #icon>
              <span class="i-lucide-trash-2 icon-xs" aria-hidden="true" />
            </template>
            清空日志
          </n-button>
        </template>
        清空 logs/ 目录下的全部日志文件？此操作不可恢复。
      </n-popconfirm>
      <span v-if="dir" class="text-xs text-tertiary truncate max-w-[420px]" :title="dir">{{ dir }}</span>
    </div>

    <p class="m-0 text-xs text-tertiary leading-relaxed">
      日志按天写入 logs/YYYY-MM-DD.log，记录后端运行事件与前端错误。
      保留 30 / 7 / 3 天会在跨天时自动清理更早的文件；选「退出软件时删除」会在退出时清空当前日志。
    </p>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { NButton, NPopconfirm, NSelect, NSwitch } from 'naive-ui'
import { logApi } from '../../services/logService'
import type { LogConfig } from '../../services/logService'
import { toMessage } from '../../utils/metaFormat'
import { toastError, toastSuccess } from '../../utils/toast'
import { logError, logInfo } from '../../utils/log'

const LEVEL_OPTIONS = [
  { label: 'error', value: 'error' },
  { label: 'warn', value: 'warn' },
  { label: 'info', value: 'info' },
  { label: 'debug', value: 'debug' },
]

const RETENTION_OPTIONS = [
  { label: '保留 30 天', value: '30' },
  { label: '保留 7 天', value: '7' },
  { label: '保留 3 天', value: '3' },
  { label: '退出软件时删除', value: 'exit' },
]

const loading = ref(false)
const saving = ref(false)
const clearing = ref(false)
const enabled = ref(true)
const level = ref('info')
const retention = ref('30')
const dir = ref('')

function currentConfig(): LogConfig {
  return { enabled: enabled.value, level: level.value, retention: retention.value }
}

async function load() {
  loading.value = true
  try {
    const cfg = await logApi.getConfig()
    enabled.value = cfg.enabled
    level.value = cfg.level
    retention.value = cfg.retention
    dir.value = await logApi.dir()
  } catch (err) {
    logError('settings', err, '读取日志设置失败')
    toastError('读取日志设置失败', { description: toMessage(err) })
  } finally {
    loading.value = false
  }
}

async function save() {
  if (saving.value) return
  saving.value = true
  try {
    await logApi.setConfig(currentConfig())
    logInfo('settings', `保存日志设置: 启用=${enabled.value} 级别=${level.value} 保留=${retention.value}`)
  } catch (err) {
    logError('settings', err, '保存日志设置失败')
    toastError('保存日志设置失败', { description: toMessage(err) })
    await load()
  } finally {
    saving.value = false
  }
}

async function onLevelChange(value: string) {
  level.value = value
  await save()
}

async function onRetentionChange(value: string) {
  retention.value = value
  await save()
}

async function openDir() {
  try {
    await logApi.openDir()
  } catch (err) {
    logError('settings', err, '打开日志目录失败')
    toastError('打开日志目录失败', { description: toMessage(err) })
  }
}

async function clearLogs() {
  if (clearing.value) return
  clearing.value = true
  try {
    const removed = await logApi.clear()
    toastSuccess(removed > 0 ? `已清空 ${removed} 个日志文件` : '当前没有日志文件')
  } catch (err) {
    logError('settings', err, '清空日志失败')
    toastError('清空日志失败', { description: toMessage(err) })
  } finally {
    clearing.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.log-settings {
  width: 100%;
}

</style>
