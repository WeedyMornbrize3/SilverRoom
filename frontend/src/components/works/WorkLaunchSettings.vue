<!-- frontend/src/components/works/WorkLaunchSettings.vue
     作品详情「启动设置」tab：启动方式、启动程序、启动参数、监视程序、管理员运行、启动前/退出后脚本与当前运行状态。
     状态与保存动作在 frontend/src/stores/metaStore.ts，这里只维护表单草稿。 -->
<template>
  <div class="work-launch-settings">
    <section class="launch-card">
      <header class="launch-card-head">
        <span class="i-lucide-rocket icon-md text-brand" aria-hidden="true" />
        <h3 class="m-0 text-sm font-semibold text-primary">启动与监视</h3>
        <span class="launch-head-note">启动程序负责把游戏拉起来；监视程序用于运行状态、计时与截图提醒</span>
      </header>

      <div class="launch-rows">
        <div class="launch-row">
          <div class="launch-label">
            <span class="launch-label-text">启动方式</span>
            <span class="launch-label-hint">Steam 源可选通过 Steam 客户端启动</span>
          </div>
          <div class="launch-control">
            <SegmentedControl
              v-model="draft.mode"
              :options="modeOptions"
              aria-label="启动方式"
              size="medium"
            />
          </div>
        </div>

        <div class="launch-row">
          <div class="launch-label">
            <span class="launch-label-text">启动程序</span>
            <span class="launch-label-hint">exe / bat / cmd / lnk；留空则直接启动监视程序</span>
          </div>
          <div class="launch-control">
            <div class="launch-file">
              <n-input
                :value="draft.launchPath"
                size="small"
                readonly
                placeholder="跟随监视程序"
                :title="draft.launchPath"
              />
              <n-button size="small" :disabled="saving" @click="pickLaunchPath">选择文件</n-button>
              <n-button
                v-if="draft.launchPath"
                size="small"
                quaternary
                :disabled="saving"
                @click="draft.launchPath = ''"
              >
                清除
              </n-button>
            </div>
          </div>
        </div>

        <div class="launch-row">
          <div class="launch-label">
            <span class="launch-label-text">启动参数</span>
            <span class="launch-label-hint">原样追加到启动程序后面，如 --windowed -lang zh</span>
          </div>
          <div class="launch-control">
            <n-input
              v-model:value="draft.launchArgs"
              size="small"
              placeholder="可选启动参数"
              :maxlength="500"
            />
          </div>
        </div>

        <div class="launch-row">
          <div class="launch-label">
            <span class="launch-label-text">监视程序</span>
            <span class="launch-label-hint">必须是 .exe；留空且启动程序是 exe 时自动监视启动程序</span>
          </div>
          <div class="launch-control">
            <div class="launch-file">
              <n-input
                :value="draft.monitorPath"
                size="small"
                readonly
                placeholder="未设置"
                :title="draft.monitorPath"
              />
              <n-button size="small" :disabled="saving" @click="pickMonitorPath">选择 exe</n-button>
              <n-button
                v-if="draft.monitorPath"
                size="small"
                quaternary
                :disabled="saving"
                @click="draft.monitorPath = ''"
              >
                清除
              </n-button>
            </div>
          </div>
        </div>

        <div class="launch-row">
          <div class="launch-label">
            <span class="launch-label-text">以管理员身份运行</span>
            <span class="launch-label-hint">启动时弹出 UAC；此时无启动进程 PID，靠监视程序判断运行</span>
          </div>
          <div class="launch-control">
            <n-switch v-model:value="draft.runAsAdmin" size="small" aria-label="以管理员身份运行" />
          </div>
        </div>

        <div class="launch-row">
          <div class="launch-label">
            <span class="launch-label-text">启动前脚本</span>
            <span class="launch-label-hint">.bat / .cmd / .ps1；同步执行，失败则不启动游戏，最长等待 60 秒</span>
          </div>
          <div class="launch-control">
            <div class="launch-file">
              <n-input
                :value="draft.preLaunchScript"
                size="small"
                readonly
                placeholder="未设置"
                :title="draft.preLaunchScript"
              />
              <n-button size="small" :disabled="saving" @click="pickScript('pre')">选择脚本</n-button>
              <n-button
                v-if="draft.preLaunchScript"
                size="small"
                quaternary
                :disabled="saving"
                @click="draft.preLaunchScript = ''"
              >
                清除
              </n-button>
            </div>
          </div>
        </div>

        <div class="launch-row">
          <div class="launch-label">
            <span class="launch-label-text">退出后脚本</span>
            <span class="launch-label-hint">.bat / .cmd / .ps1；监视程序退出并结算时异步执行</span>
          </div>
          <div class="launch-control">
            <div class="launch-file">
              <n-input
                :value="draft.postExitScript"
                size="small"
                readonly
                placeholder="未设置"
                :title="draft.postExitScript"
              />
              <n-button size="small" :disabled="saving" @click="pickScript('post')">选择脚本</n-button>
              <n-button
                v-if="draft.postExitScript"
                size="small"
                quaternary
                :disabled="saving"
                @click="draft.postExitScript = ''"
              >
                清除
              </n-button>
            </div>
          </div>
        </div>
      </div>

      <footer class="launch-actions">
        <span v-if="dirty" class="launch-dirty">有未保存的改动</span>
        <n-button size="small" :disabled="!dirty || saving" @click="resetDraft">还原</n-button>
        <n-button
          size="small"
          type="primary"
          :loading="saving"
          :disabled="!dirty || saving"
          @click="save"
        >
          保存设置
        </n-button>
      </footer>
    </section>

    <section class="launch-card">
      <header class="launch-card-head">
        <span class="i-lucide-activity icon-md text-brand" aria-hidden="true" />
        <h3 class="m-0 text-sm font-semibold text-primary">当前状态</h3>
      </header>
      <div class="launch-status-grid">
        <div class="launch-stat">
          <span class="launch-stat-label">运行状态</span>
          <span class="launch-stat-value" :class="{ 'launch-stat-value--on': meta.gameRunning }">
            <span
              :class="meta.gameRunning ? 'i-lucide-circle-play' : 'i-lucide-circle-stop'"
              class="icon-xs"
              aria-hidden="true"
            />
            {{ meta.gameRunning ? (meta.gamePid ? `运行中（PID ${meta.gamePid}）` : '运行中') : '未运行' }}
          </span>
        </div>
        <div class="launch-stat">
          <span class="launch-stat-label">上次启动</span>
          <span class="launch-stat-value">{{ lastLaunchText }}</span>
        </div>
        <div class="launch-stat">
          <span class="launch-stat-label">累计时长</span>
          <span class="launch-stat-value tabular-nums">{{ playTimeText }}</span>
        </div>
        <div class="launch-stat launch-stat--wide">
          <span class="launch-stat-label">当前启动目标</span>
          <span class="launch-stat-value launch-stat-value--path" :title="effectiveLaunchTarget">
            {{ effectiveLaunchTarget || '未设置' }}
          </span>
        </div>
        <div class="launch-stat launch-stat--wide">
          <span class="launch-stat-label">当前监视程序</span>
          <span class="launch-stat-value launch-stat-value--path" :title="effectiveMonitorTarget">
            {{ effectiveMonitorTarget || '未设置（不计时、不截图）' }}
          </span>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { NButton, NInput, NSwitch } from 'naive-ui'
import SegmentedControl from '../ui/SegmentedControl.vue'
import { useMetaStore } from '../../stores/metaStore'
import { gameApi, type LibraryLaunchMode } from '../../services/gameService'
import { formatDuration } from '../../utils/statsChart'
import { toastError, toastSuccess } from '../../utils/toast'
import { toMessage } from '../../utils/metaFormat'

const meta = useMetaStore()
const saving = ref(false)

interface Draft {
  mode: LibraryLaunchMode
  launchPath: string
  launchArgs: string
  monitorPath: string
  runAsAdmin: boolean
  preLaunchScript: string
  postExitScript: string
}

const draft = reactive<Draft>({
  mode: 'exe',
  launchPath: '',
  launchArgs: '',
  monitorPath: '',
  runAsAdmin: false,
  preLaunchScript: '',
  postExitScript: '',
})

/** 把 store 里的保存值填进草稿（打开作品、保存成功后调用） */
function resetDraft() {
  draft.mode = meta.effectiveLaunchMode
  draft.launchPath = meta.launchPath
  draft.launchArgs = meta.launchArgs
  draft.monitorPath = meta.monitorPath
  draft.runAsAdmin = meta.runAsAdmin
  draft.preLaunchScript = meta.preLaunchScript
  draft.postExitScript = meta.postExitScript
}

resetDraft()

// 换作品时重置草稿；同一作品的轮询刷新不覆盖正在编辑的表单。
watch(
  () => `${meta.source}:${meta.work?.id ?? ''}`,
  () => resetDraft(),
)

const modeOptions = computed(() => {
  const options = [
    { value: 'exe', label: '本地程序' },
    { value: 'steam', label: '通过 Steam', disabled: meta.source !== 'steam' },
  ]
  return options
})

const dirty = computed(
  () =>
    draft.mode !== meta.effectiveLaunchMode ||
    draft.launchPath !== meta.launchPath ||
    draft.launchArgs !== meta.launchArgs ||
    draft.monitorPath !== meta.monitorPath ||
    draft.runAsAdmin !== meta.runAsAdmin ||
    draft.preLaunchScript !== meta.preLaunchScript ||
    draft.postExitScript !== meta.postExitScript,
)

const effectiveLaunchTarget = computed(() => draft.launchPath || meta.monitorPath)
const effectiveMonitorTarget = computed(() => {
  if (draft.monitorPath) return draft.monitorPath
  return /\.exe$/i.test(draft.launchPath) ? draft.launchPath : ''
})

const lastLaunchText = computed(() => {
  const raw = meta.lastLaunchAt
  if (!raw) return '从未启动'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
})

const playTimeText = computed(() => formatDuration(Number(meta.playTimeTotalSeconds) || 0))

async function pickLaunchPath() {
  const picked = await gameApi.pickLaunchFile('选择「启动程序」（exe / bat / cmd / lnk）')
  if (picked) draft.launchPath = picked
}

async function pickMonitorPath() {
  const picked = await gameApi.pickExecutable('选择「监视程序」（.exe）')
  if (picked) draft.monitorPath = picked
}

async function pickScript(kind: 'pre' | 'post') {
  const picked = await gameApi.pickScriptFile(kind === 'pre' ? '选择启动前脚本' : '选择退出后脚本')
  if (!picked) return
  if (kind === 'pre') draft.preLaunchScript = picked
  else draft.postExitScript = picked
}

async function save() {
  if (!dirty.value || saving.value) return
  saving.value = true
  try {
    const ok = await meta.saveLaunchConfig({ ...draft })
    if (ok) {
      resetDraft()
      toastSuccess('启动设置已保存')
    }
  } catch (err) {
    toastError('保存启动设置失败', { description: toMessage(err) })
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.work-launch-settings {
  display: flex;
  flex-direction: column;
  gap: 14px;
  container-type: inline-size;
  container-name: launch-settings;
  min-width: 0;
}

.launch-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px 18px;
  border-radius: 12px;
  border: 1px solid var(--work-dyn-border, var(--color-border-light));
  background: var(--work-dyn-card, var(--color-bg-secondary));
  min-width: 0;
}

.launch-card-head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  min-width: 0;
}

.launch-head-note {
  font-size: 12px;
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.launch-rows {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.launch-row {
  display: flex;
  align-items: flex-start;
  gap: 16px;
  padding: 10px 0;
  border-top: 1px solid var(--color-border-light);
  min-width: 0;
}

.launch-label {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex: 0 0 min(260px, 40%);
  min-width: 0;
}

.launch-label-text {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text-primary);
}

.launch-label-hint {
  font-size: 11px;
  line-height: 1.5;
  color: var(--color-text-tertiary);
}

.launch-control {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.launch-file {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.launch-file :deep(.n-input) {
  flex: 1;
  min-width: 0;
}

.launch-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding-top: 4px;
}

.launch-dirty {
  margin-right: auto;
  font-size: 12px;
  color: var(--color-warning);
}

.launch-status-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.launch-stat {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--color-bg-tertiary);
  min-width: 0;
}

.launch-stat--wide {
  grid-column: 1 / -1;
}

.launch-stat-label {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.launch-stat-value {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 13px;
  color: var(--color-text-primary);
  min-width: 0;
}

.launch-stat-value--on {
  color: var(--color-success);
}

.launch-stat-value--path {
  display: block;
  font-size: 12px;
  line-height: 1.5;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@container launch-settings (max-width: 620px) {
  .launch-row {
    flex-direction: column;
    gap: 6px;
  }

  .launch-label {
    flex: none;
    width: 100%;
  }

  .launch-status-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
