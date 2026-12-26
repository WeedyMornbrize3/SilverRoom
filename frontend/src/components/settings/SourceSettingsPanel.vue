<!-- frontend/src/components/settings/SourceSettingsPanel.vue
     设置页「数据源与补源顺序」面板：启用/自动补源开关、顺序调整、各来源 OAuth 授权状态与登录操作。
     配置存 SQLite app_settings（sources.config）；Bangumi/Hikarinagi 令牌由后端存并加密，前端只拿状态。 -->
<template>
  <div class="source-settings">
    <p class="m-0 text-xs text-tertiary leading-relaxed">
      入库与手动刷新时，主数据源缺失的字段会按下面的顺序自动到其他来源按名称搜索补齐（只补空值）。
    </p>

    <div v-if="loading" class="text-xs text-tertiary py-2">加载数据源配置…</div>
    <ul v-else class="source-list">
      <li
        v-for="(item, index) in list"
        :key="item.id"
        class="source-item"
        :class="{ 'source-item--dragging': draggingId === item.id }"
        :data-source-id="item.id"
      >
        <div class="source-row">
          <div class="source-main">
            <button
              type="button"
              class="source-drag-handle"
              aria-label="按住拖拽调整数据源顺序"
              title="按住拖拽调整补源优先级"
              @pointerdown.stop.prevent="startDrag($event, item)"
            >
              <span class="i-lucide-grip-vertical icon-sm" aria-hidden="true" />
            </button>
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
          </div>
        </div>

        <!-- 需要登录的来源：行内授权区（Bangumi / Hikarinagi 都是用户级 OAuth） -->
        <div v-if="isAuthSource(item)" class="source-auth">
          <div class="source-auth-bar">
            <span
              class="source-auth-state"
              :class="{ 'source-auth-state--on': authStates[item.id]?.authorized }"
            >
              <img
                v-if="authStates[item.id]?.authorized && authStates[item.id]?.accountAvatar"
                class="source-auth-avatar"
                :src="authStates[item.id]?.accountAvatar"
                alt=""
                referrerpolicy="no-referrer"
                @error="onAvatarError"
              />
              <span
                v-else
                :class="authStates[item.id]?.authorized ? 'i-lucide-shield-check' : 'i-lucide-shield'"
                class="icon-xs"
                aria-hidden="true"
              />
              {{ authStatusText(item) }}
            </span>
            <span v-if="authBusy" class="source-auth-waiting">等待浏览器中完成授权…（页面报错可点取消授权重试）</span>
            <div class="source-auth-buttons">
              <n-button
                v-if="!authStates[item.id]?.authorized"
                size="small"
                type="primary"
                :loading="authBusy"
                :disabled="authBusy"
                @click="submitAuth(item)"
              >
                授权登录
              </n-button>
              <n-button
                v-if="authStates[item.id]?.authorized"
                size="small"
                :disabled="authBusy"
                @click="relogin(item)"
              >
                重新授权
              </n-button>
              <n-button
                v-if="authStates[item.id]?.authorized"
                size="small"
                quaternary
                type="error"
                :disabled="authBusy"
                @click="logout(item)"
              >
                退出登录
              </n-button>
              <n-button
                v-if="authBusy"
                size="small"
                :loading="authCancelling"
                :disabled="authCancelling"
                @click="cancelAuth(item)"
              >
                取消授权
              </n-button>
            </div>
          </div>
        </div>
      </li>
    </ul>

    <p class="m-0 text-[11px] text-tertiary leading-relaxed">
      「启用」控制该来源是否参与自动补缺；「自动补源」控制入库 / 刷新时是否自动按名称搜索
      （关闭后仍可在编辑页「数据源」卡片里手动选择它补全）。
      需要登录的来源（Bangumi / Hikarinagi）在对应行里授权登录；未配置时 Bangumi 仍可匿名读取公开数据。
    </p>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import { NButton, NSwitch } from 'naive-ui'
import SourceIcon from '../ui/SourceIcon.vue'
import { settingsApi, type SourceAuthState, type SourceSetting } from '../../services/settingsService'
import { LIBRARY_SOURCES, sourceLabelOf } from '../../services/sources'
import { toastError, toastSuccess } from '../../utils/toast'

const loading = ref(true)
const saving = ref(false)
const list = ref<SourceSetting[]>([])

/** 各需要授权的来源的当前授权状态（source → state） */
const authStates = reactive<Record<string, SourceAuthState | undefined>>({})
const authBusy = ref(false)
const authCancelling = ref(false)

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

function isAuthSource(item: SourceSetting): boolean {
  return !!item.authKind && item.authKind !== 'none'
}

async function load() {
  loading.value = true
  try {
    const rows = await settingsApi.getSourceSettings()
    list.value = rows.length ? rows : fallbackList()
    // 需要授权的来源逐个读状态（不阻塞列表显示；失败只显示未知状态）
    for (const item of list.value) {
      if (!isAuthSource(item)) continue
      try {
        authStates[item.id] = await settingsApi.getSourceAuth(item.id)
      } catch {
        authStates[item.id] = undefined
      }
    }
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

// ===== 拖拽排序 =====
const draggingId = ref<string | null>(null)
let dragState: { sourceId: string; moved: boolean } | null = null

function startDrag(event: PointerEvent, item: SourceSetting) {
  if (event.button !== 0 || saving.value) return
  dragState = { sourceId: item.id, moved: false }
  draggingId.value = item.id
  window.addEventListener('pointermove', onDragMove)
  window.addEventListener('pointerup', endDrag)
  window.addEventListener('pointercancel', endDrag)
  document.body.style.cursor = 'grabbing'
  document.body.style.userSelect = 'none'
}

function onDragMove(event: PointerEvent) {
  if (!dragState) return
  const target = document
    .elementFromPoint(event.clientX, event.clientY)
    ?.closest('[data-source-id]') as HTMLElement | null
  if (!target) return
  const targetId = target.getAttribute('data-source-id') ?? ''
  if (!targetId || targetId === dragState.sourceId) return
  const from = list.value.findIndex((item) => item.id === dragState?.sourceId)
  const to = list.value.findIndex((item) => item.id === targetId)
  if (from < 0 || to < 0 || from === to) return
  const next = [...list.value]
  const [moved] = next.splice(from, 1)
  next.splice(to, 0, moved)
  list.value = next.map((row, i) => ({ ...row, order: i }))
  dragState.moved = true
}

function endDrag() {
  const state = dragState
  dragState = null
  draggingId.value = null
  window.removeEventListener('pointermove', onDragMove)
  window.removeEventListener('pointerup', endDrag)
  window.removeEventListener('pointercancel', endDrag)
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  if (state?.moved) void persist()
}

// ===== 授权 =====

function authStatusText(item: SourceSetting): string {
  const state = authStates[item.id]
  if (!state) return item.id === 'bangumi' ? '未登录（可匿名读取公开数据）' : '未配置授权'
  if (state.authorized) {
    const parts = ['已授权']
    if (state.accountName) parts.push(state.accountName)
    else if (state.account) parts.push(state.account)
    if (state.expiresAt) {
      const date = new Date(state.expiresAt)
      if (!Number.isNaN(date.getTime())) {
        const pad = (n: number) => String(n).padStart(2, '0')
        parts.push(
          `有效期至 ${date.getMonth() + 1}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`,
        )
      }
    }
    return parts.join(' · ')
  }
  if (state.message) return state.message
  if (item.id === 'bangumi') {
    return state.hasClientSecret && !state.credentialsBuiltin
      ? '凭据已保存，尚未登录（可匿名读取公开数据）'
      : '未登录（可匿名读取公开数据）'
  }
  return '未授权'
}

function authErrorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

function isOAuthCancelError(err: unknown): boolean {
  return authErrorMessage(err).includes('授权已取消')
}

function onAvatarError(event: Event) {
  const img = event.target as HTMLImageElement | null
  if (img) img.style.display = 'none'
}

/** 发起授权流程（两个来源都会自动打开系统浏览器，开发者凭据由后台隐藏文件提供） */
async function submitAuth(item: SourceSetting) {
  if (authBusy.value) return
  authBusy.value = true
  try {
    const state = await settingsApi.authorizeSource(item.id)
    authStates[item.id] = state
    toastSuccess(`${item.label} 授权成功`)
  } catch (err) {
    if (isOAuthCancelError(err)) return
    toastError('数据源授权失败', { description: authErrorMessage(err) })
  } finally {
    authBusy.value = false
  }
}

/** 已登录后重新走一次 OAuth（用已保存的凭据 / 内置公共客户端） */
async function relogin(item: SourceSetting) {
  if (authBusy.value) return
  authBusy.value = true
  try {
    const state = await settingsApi.authorizeSource(item.id)
    authStates[item.id] = state
    toastSuccess(`${item.label} 授权成功`)
  } catch (err) {
    if (isOAuthCancelError(err)) return
    toastError(`${item.label} 重新授权失败`, { description: authErrorMessage(err) })
  } finally {
    authBusy.value = false
  }
}

async function cancelAuth(item: SourceSetting) {
  if (authCancelling.value) return
  authCancelling.value = true
  try {
    await settingsApi.cancelSourceAuth(item.id)
    toastSuccess('已取消授权，可重新尝试')
  } catch (err) {
    toastError('取消授权失败', { description: authErrorMessage(err) })
  } finally {
    authCancelling.value = false
  }
}

async function logout(item: SourceSetting) {
  if (authBusy.value) return
  authBusy.value = true
  try {
    await settingsApi.logoutSource(item.id)
    authStates[item.id] = await settingsApi.getSourceAuth(item.id)
    toastSuccess(`已退出 ${item.label} 登录`)
  } catch (err) {
    toastError('退出登录失败', { description: authErrorMessage(err) })
  } finally {
    authBusy.value = false
  }
}

onMounted(() => {
  void load()
})

onUnmounted(() => {
  endDrag()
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

.source-item {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  border: 1px solid var(--color-border-light);
  border-radius: 10px;
  background: var(--color-bg-tertiary);
}

.source-item--dragging {
  opacity: 0.65;
}

.source-drag-handle {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 28px;
  flex-shrink: 0;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: grab;
  touch-action: none;
  transition: background-color var(--motion-fast) var(--ease-enter), color var(--motion-fast) var(--ease-enter);
}

.source-drag-handle:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.source-drag-handle:active {
  cursor: grabbing;
}

.source-row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  min-width: 0;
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
  color: var(--color-brand-text);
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

/* ===== 授权区 ===== */
.source-auth {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 8px;
  border-top: 1px dashed var(--color-border-light);
  min-width: 0;
}

.source-auth-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  min-width: 0;
}

.source-auth-state {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  font-size: 12px;
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

.source-auth-state--on {
  color: var(--color-success);
}

.source-auth-avatar {
  width: 20px;
  height: 20px;
  flex-shrink: 0;
  border-radius: 9999px;
  object-fit: cover;
  background: var(--color-bg-secondary);
}

.source-auth-buttons {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-left: auto;
}

.source-auth-waiting {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

</style>
