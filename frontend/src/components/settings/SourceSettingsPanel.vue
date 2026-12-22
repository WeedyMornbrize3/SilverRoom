<!-- frontend/src/components/settings/SourceSettingsPanel.vue
     #67（2026-12-20 用户口径）：设置页「数据源与补源顺序」面板。
       · 列出所有已注册数据源，可开关「启用 / 自动补源」、上移下移调整补源顺序；
       · 配置存在 SQLite app_settings（sources.config），后端自动补缺按同一份顺序读；
       · 每个来源显示登录说明与文档链接；
       · 2026-12-22 #63：Bangumi 与 Hikarinagi 都是用户级 OAuth（按各自控制台登记的回调地址回调）；
         开发者凭据由后端隐藏文件 oauth_credentials.local.go 提供，设置页不展示任何开发者配置，
         只保留授权状态 + 授权登录 / 重新授权 / 退出登录；令牌由后端存 app_settings 并用 DPAPI 加密，
         前端只拿状态（不接触 secret / access token）。 -->
<template>
  <div class="source-settings">
    <p class="m-0 text-xs text-tertiary leading-relaxed">
      入库与手动刷新时，主数据源缺失的字段会按下面的顺序自动到其他来源按名称搜索补齐（只补空值）。
    </p>

    <div v-if="loading" class="text-xs text-tertiary py-2">加载数据源配置…</div>
    <ul v-else class="source-list">
      <li v-for="(item, index) in list" :key="item.id" class="source-item">
        <div class="source-row">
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
import { onMounted, reactive, ref } from 'vue'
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

function move(index: number, delta: number) {
  const target = index + delta
  if (target < 0 || target >= list.value.length) return
  const next = [...list.value]
  ;[next[index], next[target]] = [next[target], next[index]]
  list.value = next.map((item, i) => ({ ...item, order: i }))
  void persist()
}

// ===== 授权（#63）=====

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

/* ===== 授权区（#63）===== */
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
