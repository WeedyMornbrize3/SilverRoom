<!-- frontend/src/components/works/SaveManagerModal.vue
     游戏存档管理（2026-12-21 用户 B 组 TODO）：
       · 从作品顶部栏「打开存档」进入：有存档直接开文件夹；没有存档（missing=true）时弹出本弹窗；
       · 列出候选存档路径（自动探测的 + 手动添加的）：打开 / 设为默认 / 移除；
       · 底部操作：重新搜索（rescan，保留手动项）/ 选择存档文件夹（系统文件夹选择框）/ 关闭；
       · 空态明确提醒「没找到存档位置」，引导重新搜索或手动选择（用户口径：没找到要提醒用户）。
     弹窗用 naive 的 n-modal（preset=card）：遮罩/Esc/焦点圈定由 naive 处理；
     宽 min(640px, calc(100vw - 48px))，内容过长时内部滚动。 -->
<template>
  <n-modal
    :show="show"
    preset="card"
    title="游戏存档"
    :style="{ width: 'min(640px, calc(100vw - 48px))' }"
    :mask-closable="true"
    :close-on-esc="true"
    :class="'save-manager-modal'"
    @update:show="(value: boolean) => emit('update:show', value)"
  >
    <div class="save-manager">
      <p class="save-manager__sub">
        <span class="i-lucide-save icon-xs" aria-hidden="true" />
        <span class="truncate">{{ workName || workId }}</span>
        <span class="text-tertiary">
          · 共 {{ paths.length }} 个候选路径<template v-if="paths.length > 1">（点击对应行的「打开」即可打开该位置）</template>
        </span>
      </p>

      <p
        v-if="notice"
        class="save-manager__notice"
        role="status"
        aria-live="polite"
      >
        <span class="i-lucide-info icon-xs" aria-hidden="true" />
        {{ notice }}
      </p>

      <!-- 加载：与列表行同高，避免加载完高度跳一下 -->
      <div v-if="loading" class="save-manager__list" aria-busy="true">
        <div v-for="i in 3" :key="`sk-${i}`" class="save-row save-row--skeleton">
          <n-skeleton text style="width: 70%" />
          <n-skeleton text style="width: 28%; margin-left: auto" />
        </div>
      </div>

      <!-- 空态 -->
      <div v-else-if="!paths.length" class="save-manager__empty">
        <span class="i-lucide-folder-search save-manager__empty-icon" aria-hidden="true" />
        <p class="m-0 text-sm text-primary">没有找到这个游戏的存档位置</p>
        <p class="m-0 text-xs text-tertiary leading-relaxed">
          自动搜索只检查常见位置（游戏目录 _Data、Documents、AppData、Unity / Godot 用户目录等）。
          可以点「重新搜索」再试一次，或点「选择存档文件夹」手动指定。
        </p>
      </div>

      <!-- 候选列表 -->
      <ul v-else class="save-manager__list">
        <li
          v-for="item in paths"
          :key="item.id"
          class="save-row"
          :class="{ 'save-row--missing': !item.exists }"
        >
          <div class="save-row__main">
            <div class="save-row__title">
              <span class="save-row__label">{{ item.label || kindLabel(item.kind) }}</span>
              <span v-if="item.kind === 'manual'" class="save-badge">手动</span>
              <span v-if="!item.exists" class="save-badge save-badge--missing">目录不存在</span>
            </div>
            <span class="save-row__path" :title="item.path">{{ item.path }}</span>
          </div>

          <div class="save-row__actions">
            <n-button
              size="tiny"
              secondary
              type="primary"
              :disabled="!item.exists || busy"
              :aria-label="`打开存档文件夹 ${item.path}`"
              @click="openRow(item)"
            >
              <template #icon>
                <span class="i-lucide-folder-open icon-xs" aria-hidden="true" />
              </template>
              打开
            </n-button>

            <n-popconfirm
              positive-text="移除"
              negative-text="取消"
              @positive-click="removeRow(item)"
            >
              <template #trigger>
                <n-button
                  quaternary
                  size="tiny"
                  :disabled="busy"
                  :aria-label="`移除存档路径 ${item.path}`"
                >
                  <template #icon>
                    <span class="i-lucide-trash-2 icon-xs" aria-hidden="true" />
                  </template>
                  移除
                </n-button>
              </template>
              移除这条存档路径？
            </n-popconfirm>
          </div>
        </li>
      </ul>

      <div class="save-manager__footer">
        <n-button
          size="small"
          :loading="rescanning"
          :disabled="busy"
          @click="rescan"
        >
          <template #icon>
            <span class="i-lucide-refresh-cw icon-sm" aria-hidden="true" />
          </template>
          {{ rescanning ? '搜索中' : '重新搜索' }}
        </n-button>
        <n-button
          size="small"
          :loading="adding"
          :disabled="busy"
          @click="pickFolder"
        >
          <template #icon>
            <span class="i-lucide-folder-plus icon-sm" aria-hidden="true" />
          </template>
          选择存档文件夹
        </n-button>
        <n-button
          size="small"
          :loading="pickingGameFolder"
          :disabled="busy"
          @click="pickGameFolder"
        >
          <template #icon>
            <span class="i-lucide-gamepad-2 icon-sm" aria-hidden="true" />
          </template>
          选择游戏文件夹
        </n-button>
        <n-button size="small" class="ml-auto" @click="emit('update:show', false)">关闭</n-button>
      </div>
    </div>
  </n-modal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NButton, NModal, NPopconfirm, NSkeleton } from 'naive-ui'
import { saveApi, type SavePath } from '../../services/saveService'
import { scanApi } from '../../services/scanService'
import type { LibrarySource } from '../../services/libraryService'
import { toastError } from '../../utils/toast'

const props = withDefaults(
  defineProps<{
    show: boolean
    workId: string
    workName?: string
    source?: LibrarySource | string
  }>(),
  { workName: '', source: 'dlsite' },
)

const emit = defineEmits<{
  'update:show': [show: boolean]
}>()

const loading = ref(false)
const rescanning = ref(false)
const adding = ref(false)
const pickingGameFolder = ref(false)
const busy = computed(() => loading.value || rescanning.value || adding.value || pickingGameFolder.value)
const paths = ref<SavePath[]>([])
const notice = ref('')

const KIND_LABELS: Record<string, string> = {
  local: '游戏目录',
  unity: 'Unity 用户数据',
  godot: 'Godot 用户数据',
  documents: '文档目录',
  mygames: 'My Games',
  appdata: 'AppData',
  manual: '手动添加',
}

function kindLabel(kind: string): string {
  return KIND_LABELS[kind] ?? kind ?? '存档路径'
}

/** 打开时加载一次候选列表 */
async function loadList() {
  if (!props.workId) return
  loading.value = true
  notice.value = ''
  try {
    paths.value = await saveApi.list(props.workId, props.source)
  } catch (err) {
    notice.value = `读取存档路径失败：${err instanceof Error ? err.message : String(err)}`
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.show, props.workId, props.source] as const,
  ([show]) => {
    if (show) {
      void loadList()
    } else {
      notice.value = ''
    }
  },
  { immediate: true },
)

async function rescan() {
  if (rescanning.value || busy.value || !props.workId) return
  rescanning.value = true
  notice.value = ''
  try {
    let result = await saveApi.rescan(props.workId, props.source)
    if (result.needGameFolder && !result.found) {
      // 库里没有游戏安装目录 → 引导选一次游戏安装文件夹，再按该目录重新搜索
      pickingGameFolder.value = true
      let folder = ''
      try {
        folder = await scanApi.pickDirectory(`选择「${props.workName || props.workId}」的游戏安装文件夹`)
      } finally {
        pickingGameFolder.value = false
      }
      if (folder) {
        result = await saveApi.rescanFromFolder(props.workId, props.source, folder)
      } else {
        notice.value = result.message || '还没有记录游戏安装目录，请选择游戏安装文件夹'
        return
      }
    }
    paths.value = result.paths ?? []
    if (!result.found && !result.needGameFolder) {
      notice.value = result.message || '没有自动找到存档位置，请手动选择存档文件夹'
    }
  } catch (err) {
    toastError('重新搜索存档失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    rescanning.value = false
  }
}

/** 主动指定游戏安装文件夹并重新搜索（本地 SaveData 等就在这里被扫出来） */
async function pickGameFolder() {
  if (pickingGameFolder.value || busy.value || !props.workId) return
  pickingGameFolder.value = true
  notice.value = ''
  try {
    const folder = await scanApi.pickDirectory(`选择「${props.workName || props.workId}」的游戏安装文件夹`)
    if (!folder) return
    const result = await saveApi.rescanFromFolder(props.workId, props.source, folder)
    paths.value = result.paths ?? []
    if (!result.found) {
      notice.value = result.message || '该游戏目录下没有找到存档位置'
    }
  } catch (err) {
    toastError('搜索游戏文件夹失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    pickingGameFolder.value = false
  }
}

async function pickFolder() {
  if (adding.value || busy.value || !props.workId) return
  adding.value = true
  try {
    const folder = await scanApi.pickDirectory(`选择「${props.workName || props.workId}」的存档文件夹`)
    if (!folder) return
    paths.value = await saveApi.add(props.workId, props.source, folder)
    notice.value = ''
  } catch (err) {
    toastError('添加存档文件夹失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    adding.value = false
  }
}

async function removeRow(item: SavePath) {
  if (busy.value || !props.workId) return
  try {
    paths.value = await saveApi.remove(props.workId, props.source, item.id)
  } catch (err) {
    toastError('移除存档路径失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

async function openRow(item: SavePath) {
  try {
    const result = await saveApi.openPath(item.path)
    if (result.missing) {
      notice.value = result.message || '存档文件夹不存在'
    }
  } catch (err) {
    toastError('打开存档文件夹失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}
</script>

<style scoped>
.save-manager {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.save-manager__sub {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0;
  font-size: 12px;
  color: var(--color-text-secondary);
  min-width: 0;
}

.save-manager__notice {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--color-bg-tertiary);
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.5;
}

.save-manager__notice .icon-xs {
  flex-shrink: 0;
  margin-top: 2px;
}

.save-manager__list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: min(48vh, 360px);
  overflow-y: auto;
  scrollbar-width: thin;
}

.save-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding: 8px 10px;
  border: 1px solid var(--color-border-light);
  border-radius: 10px;
  background: var(--color-bg-secondary);
}

.save-row--missing {
  opacity: 0.72;
}

.save-row--skeleton {
  min-height: 52px;
}

.save-row__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.save-row__title {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 12px;
  color: var(--color-text-primary);
}

.save-row__label {
  font-weight: 500;
}

.save-row__path {
  font-size: 11px;
  color: var(--color-text-tertiary);
  line-height: 1.5;
  word-break: break-all;
}

.save-row__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
  margin-left: auto;
}

.save-badge {
  display: inline-block;
  padding: 0 6px;
  border-radius: 999px;
  background: var(--color-bg-tertiary);
  color: var(--color-text-secondary);
  font-size: 10px;
  line-height: 16px;
}

.save-badge--missing {
  background: color-mix(in srgb, var(--color-danger) 14%, transparent);
  color: var(--color-danger);
}

.save-manager__empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 22px 16px;
  border: 1px dashed var(--color-border);
  border-radius: 10px;
  text-align: center;
  background: var(--color-bg-secondary);
}

.save-manager__empty-icon {
  font-size: 28px;
  color: var(--color-text-tertiary);
}

.save-manager__footer {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding-top: 2px;
}
</style>
