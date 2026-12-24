<!-- frontend/src/components/settings/PluginSettingsPanel.vue
     插件管理面板：列出 <数据目录>/plugins/<id>/ 发现的插件，支持启用（信任确认）、禁用、重载、卸载与逐项权限撤销。
     运行期逻辑在 frontend/src/extensions/plugin/manager.ts；插件数据由后端 PluginService 管理。 -->
<template>
  <div class="plugin-settings">
    <div class="plugin-toolbar">
      <p class="plugin-hint">
        插件来自
        <code class="plugin-path">{{ pluginHost.hostInfo.pluginsDir || 'plugins/' }}</code>
        。启用前请确认来源可信：插件与宿主在同一页面运行，能访问页面 DOM 与宿主状态。
      </p>
      <div class="plugin-toolbar-actions">
        <n-button size="small" :loading="loading" @click="refresh">
          <template #icon>
            <span class="i-lucide-refresh-cw icon-xs" aria-hidden="true" />
          </template>
          刷新
        </n-button>
        <n-button size="small" @click="openDir">
          <template #icon>
            <span class="i-lucide-folder-open icon-xs" aria-hidden="true" />
          </template>
          打开插件目录
        </n-button>
      </div>
    </div>

    <p v-if="loading && !pluginHost.plugins.length" class="plugin-empty">正在扫描插件目录…</p>
    <p v-else-if="!pluginHost.plugins.length" class="plugin-empty">
      还没有发现插件。把插件包（manifest.json + dist/index.js）放到插件目录下的
      <code class="plugin-path">&lt;插件id&gt;/</code> 子目录，然后点「刷新」。
    </p>

    <ul v-else class="plugin-list">
      <li
        v-for="item in pluginHost.plugins"
        :key="item.id"
        class="plugin-item"
        :class="{ 'plugin-item--active': item.status === 'active' }"
      >
        <div class="plugin-head">
          <div class="plugin-identity">
            <img
              v-if="item.descriptor.iconDataUrl"
              class="plugin-icon-img"
              :src="item.descriptor.iconDataUrl"
              alt=""
            />
            <span v-else class="i-lucide-puzzle plugin-icon" aria-hidden="true" />
            <div class="plugin-meta">
              <div class="plugin-title-row">
                <span class="plugin-name">{{ pluginName(item) }}</span>
                <span v-if="item.descriptor.manifest?.version" class="plugin-version">
                  v{{ item.descriptor.manifest.version }}
                </span>
                <n-tag size="small" :bordered="false" :type="statusType(item)">
                  {{ statusText(item) }}
                </n-tag>
              </div>
              <div class="plugin-sub">
                <span class="plugin-id">{{ item.id }}</span>
                <span v-if="item.descriptor.manifest?.author">
                  · 作者 {{ item.descriptor.manifest.author }}
                </span>
              </div>
              <p v-if="item.descriptor.manifest?.description" class="plugin-description">
                {{ item.descriptor.manifest.description }}
              </p>
            </div>
          </div>

          <div class="plugin-actions">
            <template v-if="item.status === 'active'">
              <n-button size="small" :loading="busyId === item.id" @click="reload(item)">
                重载
              </n-button>
              <n-button size="small" :loading="busyId === item.id" @click="disable(item)">
                禁用
              </n-button>
            </template>
            <template v-else>
              <n-button
                size="small"
                type="primary"
                :disabled="Boolean(item.descriptor.error) || item.status === 'loading'"
                :loading="busyId === item.id"
                @click="requestEnable(item)"
              >
                启用
              </n-button>
              <n-button
                v-if="item.status === 'error' || item.descriptor.error"
                size="small"
                :loading="busyId === item.id"
                @click="requestReload(item)"
              >
                重新检测
              </n-button>
            </template>
            <n-button
              size="small"
              quaternary
              type="error"
              :loading="busyId === item.id"
              @click="requestUninstall(item)"
            >
              卸载
            </n-button>
          </div>
        </div>

        <p v-if="item.descriptor.error || item.error" class="plugin-error">
          <span class="i-lucide-triangle-alert icon-xs" aria-hidden="true" />
          {{ item.descriptor.error || item.error }}
        </p>

        <div v-if="permissionEntries(item).length" class="plugin-permissions">
          <div class="plugin-permissions-title">权限</div>
          <ul class="plugin-permission-list">
            <li v-for="perm in permissionEntries(item)" :key="perm.value" class="plugin-permission">
              <div class="plugin-permission-info">
                <span class="plugin-permission-name">
                  {{ perm.label }}
                  <code class="plugin-permission-key">{{ perm.value }}</code>
                </span>
                <span class="plugin-permission-desc">{{ perm.description }}</span>
              </div>
              <n-switch
                size="small"
                :value="isPermissionGranted(item, perm.value)"
                :loading="busyPermission === `${item.id}:${perm.value}`"
                :aria-label="`${pluginName(item)} 的${perm.label}权限`"
                @update:value="(value: boolean) => togglePermission(item, perm.value, value)"
              />
            </li>
          </ul>
        </div>
      </li>
    </ul>

    <!-- 启用 / 重新检测并启用：信任提示 -->
    <n-modal
      :show="Boolean(enableConfirm)"
      preset="card"
      :title="enableConfirm?.mode === 'reload' ? '重新检测并启用插件' : '启用插件'"
      :style="{ width: 'min(540px, 92vw)' }"
      :mask-closable="false"
      @update:show="(value: boolean) => !value && (enableConfirm = null)"
    >
      <div v-if="enableConfirm" class="plugin-modal-body">
        <p class="plugin-modal-text">
          即将启用
          <strong>{{ pluginName(enableConfirm.item) }}</strong>
          （{{ enableConfirm.item.id }}）。插件与宿主运行在同一页面（同进程 JS），
          安装即信任：它可以访问页面 DOM 与宿主状态，能做什么由下面的权限约束。
        </p>
        <div v-if="permissionEntries(enableConfirm.item).length" class="plugin-modal-perms">
          <div class="plugin-permissions-title">该插件声明的权限</div>
          <ul class="plugin-modal-perm-list">
            <li v-for="perm in permissionEntries(enableConfirm.item)" :key="perm.value">
              <span class="plugin-permission-name">{{ perm.label }}</span>
              <code class="plugin-permission-key">{{ perm.value }}</code>
              <span class="plugin-permission-desc">{{ perm.description }}</span>
            </li>
          </ul>
        </div>
        <p class="plugin-modal-warning">
          请只启用你信任来源的插件。启用后仍可在本页逐项撤销权限或随时禁用。
        </p>
        <div class="plugin-modal-actions">
          <n-button :disabled="confirmBusy" @click="enableConfirm = null">取消</n-button>
          <n-button type="primary" :loading="confirmBusy" @click="confirmEnableAction">
            我已了解风险，{{ enableConfirm.mode === 'reload' ? '重新检测并启用' : '启用' }}
          </n-button>
        </div>
      </div>
    </n-modal>

    <!-- 卸载二次确认 -->
    <n-modal
      :show="Boolean(uninstallConfirm)"
      preset="card"
      title="卸载插件"
      :style="{ width: 'min(480px, 92vw)' }"
      :mask-closable="false"
      @update:show="(value: boolean) => !value && (uninstallConfirm = null)"
    >
      <div v-if="uninstallConfirm" class="plugin-modal-body">
        <p class="plugin-modal-text">
          将停止并删除插件
          <strong>{{ pluginName(uninstallConfirm) }}</strong>
          的目录、数据文件（plugin-data/{{ uninstallConfirm.id }}.json）与启停状态，且不可恢复。
        </p>
        <div class="plugin-modal-actions">
          <n-button :disabled="confirmBusy" @click="uninstallConfirm = null">取消</n-button>
          <n-button type="error" :loading="confirmBusy" @click="confirmUninstallAction">卸载</n-button>
        </div>
      </div>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { NButton, NModal, NSwitch, NTag } from 'naive-ui'
import {
  PLUGIN_PERMISSIONS,
  type PluginControlItem,
  type PluginPermission,
} from '../../extensions/plugin/types'
import { pluginHost } from '../../extensions/plugin/state'
import {
  disablePlugin,
  enablePlugin,
  initPluginHost,
  openPluginsDir,
  refreshPlugins,
  reloadPlugin,
  setPluginPermission,
  uninstallPlugin,
} from '../../extensions/plugin/manager'
import { toastError, toastSuccess } from '../../utils/toast'

interface EnableConfirm {
  item: PluginControlItem
  mode: 'enable' | 'reload'
}

const loading = ref(false)
const busyId = ref('')
const busyPermission = ref('')
const enableConfirm = ref<EnableConfirm | null>(null)
const uninstallConfirm = ref<PluginControlItem | null>(null)
const confirmBusy = ref(false)

const permissionMeta = new Map(PLUGIN_PERMISSIONS.map((item) => [item.value, item]))

function permissionEntries(item: PluginControlItem) {
  const manifest = item.descriptor.manifest
  if (!manifest) return []
  return manifest.permissions.map((value) => {
    const meta = permissionMeta.get(value as PluginPermission)
    return {
      value,
      label: meta?.label ?? value,
      description: meta?.description ?? '',
    }
  })
}

function isPermissionGranted(item: PluginControlItem, permission: string): boolean {
  return !item.descriptor.revokedPermissions.includes(permission)
}

function pluginName(item: PluginControlItem): string {
  return item.descriptor.manifest?.name || item.id
}

function statusText(item: PluginControlItem): string {
  if (item.descriptor.error) return '清单无效'
  if (item.status === 'active') return '已启用'
  if (item.status === 'loading') return '加载中'
  if (item.status === 'error') return '加载失败'
  return '已禁用'
}

function statusType(item: PluginControlItem): 'success' | 'warning' | 'error' | 'default' {
  if (item.descriptor.error) return 'error'
  if (item.status === 'active') return 'success'
  if (item.status === 'loading') return 'warning'
  if (item.status === 'error') return 'error'
  return 'default'
}

function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

async function refresh(): Promise<void> {
  if (loading.value) return
  loading.value = true
  try {
    await refreshPlugins()
  } catch (err) {
    toastError('刷新插件列表失败', { description: errorText(err) })
  } finally {
    loading.value = false
  }
}

async function openDir(): Promise<void> {
  try {
    await openPluginsDir()
  } catch (err) {
    toastError('打开插件目录失败', { description: errorText(err) })
  }
}

function requestEnable(item: PluginControlItem): void {
  enableConfirm.value = { item, mode: 'enable' }
}

function requestReload(item: PluginControlItem): void {
  enableConfirm.value = { item, mode: 'reload' }
}

async function confirmEnableAction(): Promise<void> {
  const confirm = enableConfirm.value
  if (!confirm || confirmBusy.value) return
  confirmBusy.value = true
  busyId.value = confirm.item.id
  try {
    if (confirm.mode === 'reload') {
      await reloadPlugin(confirm.item.id)
      toastSuccess('插件已重新加载', { description: pluginName(confirm.item) })
    } else {
      await enablePlugin(confirm.item.id)
      toastSuccess('插件已启用', { description: pluginName(confirm.item) })
    }
    enableConfirm.value = null
  } catch (err) {
    toastError(confirm.mode === 'reload' ? '重新加载插件失败' : '启用插件失败', {
      description: errorText(err),
    })
  } finally {
    confirmBusy.value = false
    busyId.value = ''
  }
}

async function disable(item: PluginControlItem): Promise<void> {
  if (busyId.value) return
  busyId.value = item.id
  try {
    await disablePlugin(item.id)
    toastSuccess('插件已禁用', { description: pluginName(item) })
  } catch (err) {
    toastError('禁用插件失败', { description: errorText(err) })
  } finally {
    busyId.value = ''
  }
}

async function reload(item: PluginControlItem): Promise<void> {
  if (busyId.value) return
  busyId.value = item.id
  try {
    await reloadPlugin(item.id)
    toastSuccess('插件已重载', { description: pluginName(item) })
  } catch (err) {
    toastError('重载插件失败', { description: errorText(err) })
  } finally {
    busyId.value = ''
  }
}

function requestUninstall(item: PluginControlItem): void {
  uninstallConfirm.value = item
}

async function confirmUninstallAction(): Promise<void> {
  const item = uninstallConfirm.value
  if (!item || confirmBusy.value) return
  confirmBusy.value = true
  busyId.value = item.id
  try {
    await uninstallPlugin(item.id)
    toastSuccess('插件已卸载', { description: pluginName(item) })
    uninstallConfirm.value = null
  } catch (err) {
    toastError('卸载插件失败', { description: errorText(err) })
  } finally {
    confirmBusy.value = false
    busyId.value = ''
  }
}

async function togglePermission(
  item: PluginControlItem,
  permission: string,
  granted: boolean,
): Promise<void> {
  const key = `${item.id}:${permission}`
  if (busyPermission.value) return
  busyPermission.value = key
  try {
    await setPluginPermission(item.id, permission, granted)
    toastSuccess(granted ? '已恢复权限' : '已撤销权限', {
      description: `${pluginName(item)} · ${permission}`,
    })
  } catch (err) {
    toastError('修改插件权限失败', { description: errorText(err) })
  } finally {
    busyPermission.value = ''
  }
}

onMounted(() => {
  // 宿主初始化失败（例如后端未就绪）时，进入设置页再补一次
  if (!pluginHost.ready) void initPluginHost()
})
</script>

<style scoped>
.plugin-settings {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.plugin-toolbar {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.plugin-hint {
  margin: 0;
  flex: 1 1 320px;
  min-width: 0;
  font-size: 11px;
  line-height: 1.7;
  color: var(--color-text-tertiary);
  word-break: break-all;
}

.plugin-path {
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--color-bg-secondary);
  color: var(--color-text-secondary);
  font-size: 11px;
}

.plugin-toolbar-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.plugin-empty {
  margin: 0;
  padding: 14px 2px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--color-text-tertiary);
}

.plugin-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.plugin-item {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--color-border-light);
  border-radius: 10px;
  background: var(--color-bg-secondary-soft);
  transition:
    border-color var(--motion-fast) var(--ease-enter),
    background-color var(--motion-fast) var(--ease-enter);
}

.plugin-item--active {
  border-color: var(--color-primary);
}

.plugin-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.plugin-identity {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
  flex: 1;
}

.plugin-icon,
.plugin-icon-img {
  flex-shrink: 0;
  width: 34px;
  height: 34px;
  border-radius: 8px;
}

.plugin-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 20px;
  color: var(--color-brand-text);
  background: var(--color-bg-tertiary);
}

.plugin-icon-img {
  object-fit: cover;
  background: var(--color-bg-tertiary);
}

.plugin-meta {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
  flex: 1;
}

.plugin-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}

.plugin-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.plugin-version {
  font-size: 11px;
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.plugin-sub {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.plugin-id {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  overflow-wrap: anywhere;
}

.plugin-description {
  margin: 2px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}

.plugin-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.plugin-error {
  display: flex;
  align-items: flex-start;
  gap: 5px;
  margin: 0;
  padding: 7px 9px;
  border-radius: 8px;
  background: var(--color-danger-soft, var(--color-bg-tertiary));
  color: var(--color-danger);
  font-size: 11px;
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.plugin-permissions {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-top: 8px;
  border-top: 1px solid var(--color-border-light);
}

.plugin-permissions-title {
  font-size: 11px;
  font-weight: 600;
  color: var(--color-text-tertiary);
}

.plugin-permission-list,
.plugin-modal-perm-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.plugin-permission {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.plugin-permission-info {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}

.plugin-permission-name {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 12px;
  color: var(--color-text-primary);
}

.plugin-permission-key {
  padding: 0 4px;
  border-radius: 4px;
  background: var(--color-bg-tertiary);
  color: var(--color-text-tertiary);
  font-size: 10px;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
}

.plugin-permission-desc {
  font-size: 11px;
  line-height: 1.5;
  color: var(--color-text-tertiary);
}

.plugin-modal-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.plugin-modal-text,
.plugin-modal-warning {
  margin: 0;
  font-size: 13px;
  line-height: 1.7;
  color: var(--color-text-secondary);
}

.plugin-modal-warning {
  font-size: 12px;
  color: var(--color-warning, var(--color-text-secondary));
}

.plugin-modal-perms {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px;
  border-radius: 8px;
  background: var(--color-bg-secondary);
}

.plugin-modal-perm-list li {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.plugin-modal-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 2px;
}

@container settings-section (max-width: 600px) {
  .plugin-head {
    flex-direction: column;
  }

  .plugin-actions {
    justify-content: flex-start;
  }
}
</style>
