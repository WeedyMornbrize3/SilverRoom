<!-- frontend/src/components/settings/SourceSettingsPanel.vue
     #67（2026-12-20 用户口径）：设置页「数据源与补源顺序」面板。
       · 列出所有已注册数据源，可开关「启用 / 自动补源」、上移下移调整补源顺序；
       · 配置存在 SQLite app_settings（sources.config），后端自动补缺按同一份顺序读；
       · 每个来源显示登录说明与文档链接（当前 DLsite / Steam / VNDB 的元数据接口都无需登录）；
       · 改动立即保存（失败弹 toast 并保留原值）。 -->
<template>
  <div class="source-settings">
    <p class="m-0 text-xs text-tertiary leading-relaxed">
      入库与手动刷新时，主数据源缺失的字段会按下面的顺序自动到其他来源按名称搜索补齐（只补空值）。
    </p>

    <div v-if="loading" class="text-xs text-tertiary py-2">加载数据源配置…</div>
    <ul v-else class="source-list">
      <li v-for="(item, index) in list" :key="item.id" class="source-row">
        <div class="source-main">
          <span class="source-order" aria-hidden="true">{{ index + 1 }}</span>
          <SourceIcon :source="item.id" :size="18" />
          <div class="source-info">
            <span class="source-name">{{ item.label || sourceLabelOf(item.id) }}</span>
            <span class="source-note">{{ item.authNote || '元数据接口无需登录' }}</span>
            <a
              v-if="item.docsUrl"
              :href="item.docsUrl"
              class="source-docs"
              target="_blank"
              rel="noreferrer noopener"
            >
              查看文档
            </a>
          </div>
        </div>

        <div class="source-actions">
          <label class="source-toggle">
            <span>启用</span>
            <n-switch
              size="small"
              :value="item.enabled"
              :disabled="saving"
              :aria-label="`启用 ${item.label}`"
              @update:value="(value: boolean) => update(item, 'enabled', value)"
            />
          </label>
          <label class="source-toggle">
            <span>自动补源</span>
            <n-switch
              size="small"
              :value="item.supplement"
              :disabled="saving || !item.enabled"
              :aria-label="`${item.label} 作为自动补源`"
              @update:value="(value: boolean) => update(item, 'supplement', value)"
            />
          </label>
          <div class="source-move">
            <n-button
              quaternary
              size="tiny"
              :disabled="saving || index === 0"
              aria-label="上移"
              title="上移（更早尝试）"
              @click="move(index, -1)"
            >
              <template #icon>
                <span class="i-lucide-arrow-up icon-xs" aria-hidden="true" />
              </template>
            </n-button>
            <n-button
              quaternary
              size="tiny"
              :disabled="saving || index === list.length - 1"
              aria-label="下移"
              title="下移（更晚尝试）"
              @click="move(index, 1)"
            >
              <template #icon>
                <span class="i-lucide-arrow-down icon-xs" aria-hidden="true" />
              </template>
            </n-button>
          </div>
        </div>
      </li>
    </ul>

    <p class="m-0 text-[11px] text-tertiary leading-relaxed">
      「启用」控制该来源是否参与自动补缺；「自动补源」控制入库 / 刷新时是否自动按名称搜索
      （关闭后仍可在编辑页「数据源」卡片里手动选择它补全）。
      当前接入的来源均无需登录；以后需要 OAuth / 令牌的来源会在对应行提供登录入口。
    </p>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { NButton, NSwitch } from 'naive-ui'
import SourceIcon from '../ui/SourceIcon.vue'
import { settingsApi, type SourceSetting } from '../../services/settingsService'
import { LIBRARY_SOURCES, sourceLabelOf } from '../../services/sources'
import { toastError } from '../../utils/toast'

const loading = ref(true)
const saving = ref(false)
const list = ref<SourceSetting[]>([])

/** 后端不可用时的兜底：按前端来源元数据表生成默认配置 */
function fallbackList(): SourceSetting[] {
  return LIBRARY_SOURCES.map((item, index) => ({
    id: item.value,
    label: item.label,
    enabled: true,
    supplement: true,
    order: index,
    authKind: 'none',
    authNote: '元数据接口无需登录',
    docsUrl: '',
  }))
}

async function load() {
  loading.value = true
  try {
    const rows = await settingsApi.getSourceSettings()
    list.value = rows.length ? rows : fallbackList()
  } catch (err) {
    list.value = fallbackList()
    toastError('读取数据源配置失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    loading.value = false
  }
}

async function persist() {
  saving.value = true
  try {
    await settingsApi.setSourceSettings(list.value)
  } catch (err) {
    toastError('保存数据源配置失败', {
      description: err instanceof Error ? err.message : String(err),
    })
    await load()
  } finally {
    saving.value = false
  }
}

function update(item: SourceSetting, key: 'enabled' | 'supplement', value: boolean) {
  const next = list.value.map((row) =>
    row.id === item.id ? { ...row, [key]: value } : row,
  )
  if (key === 'enabled' && !value) {
    for (const row of next) {
      if (row.id === item.id) row.supplement = false
    }
  }
  if (key === 'supplement' && value) {
    for (const row of next) {
      if (row.id === item.id) row.enabled = true
    }
  }
  list.value = next
  void persist()
}

function move(index: number, delta: number) {
  const target = index + delta
  if (target < 0 || target >= list.value.length) return
  const next = [...list.value]
  ;[next[index], next[target]] = [next[target], next[index]]
  list.value = next.map((item, i) => ({ ...item, order: i }))
  void persist()
}

onMounted(() => {
  void load()
})
</script>

<style scoped>
.source-settings {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.source-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.source-row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  padding: 10px 12px;
  border: 1px solid var(--color-border-light);
  border-radius: 10px;
  background: var(--color-bg-tertiary);
}

.source-main {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  min-width: 0;
  flex: 1 1 220px;
}

.source-order {
  flex-shrink: 0;
  width: 18px;
  height: 18px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 9999px;
  background: var(--color-bg-secondary);
  color: var(--color-text-tertiary);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.source-info {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.source-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-primary);
}

.source-note {
  font-size: 11px;
  line-height: 1.5;
  color: var(--color-text-tertiary);
}

.source-docs {
  width: fit-content;
  font-size: 11px;
  color: var(--color-brand);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.source-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-left: auto;
}

.source-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.source-move {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
</style>
