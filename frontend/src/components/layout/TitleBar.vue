<!-- frontend/src/components/layout/TitleBar.vue
     自定义无边框标题栏：左侧拖拽区 + 右侧最小化 / 最大化 / 关闭。

     关闭按钮（2026-12-15 改版）：按 appStore.closeAction 行为：
       - ask   → 窗口中央弹出**与窗口等宽的长条** + 全窗口模糊遮罩，询问「最小化到托盘 / 退出程序」，
                 附「下次不再询问」勾选框与「确定」按钮；弹出后自动把系统鼠标指针移到「确定」上。
       - hide  → 直接隐藏到系统托盘
       - close → 直接退出程序
     设置页的「点击关闭时」选项与这里的「下次不再询问」共用同一份 appStore.closeAction。 -->
<template>
  <header
    class="titlebar"
    style="--wails-draggable: drag; -webkit-app-region: drag;"
  >
    <div class="titlebar-left"></div>

    <div class="relative flex items-center gap-1" style="--wails-draggable: no-drag; -webkit-app-region: no-drag">
      <n-button quaternary circle size="small" title="最小化" aria-label="最小化窗口" @click="minimize">
        <template #icon>
          <span class="i-lucide-minus icon-sm" aria-hidden="true" />
        </template>
      </n-button>

      <n-button
        quaternary
        circle
        size="small"
        :title="isMaximised ? '还原' : '最大化'"
        :aria-label="isMaximised ? '还原窗口' : '最大化窗口'"
        @click="toggleMaximize"
      >
        <template #icon>
          <span :class="isMaximised ? 'i-lucide-copy' : 'i-lucide-square'" class="icon-sm" aria-hidden="true" />
        </template>
      </n-button>

      <n-button
        class="titlebar-close"
        :class="{ 'is-open': confirmOpen }"
        quaternary
        circle
        size="small"
        title="关闭"
        aria-label="关闭窗口"
        :aria-expanded="confirmOpen"
        @click="handleCloseClick"
      >
        <template #icon>
          <span class="i-lucide-x icon-sm" aria-hidden="true" />
        </template>
      </n-button>
    </div>

    <!-- 退出确认：全窗口模糊遮罩 + 保留与窗口等宽的长条底框；
         参考图排布：标题居中在上，两个椭圆选项在下，勾选框与确定继续居中 -->
    <Teleport to="body">
      <Transition name="exit-veil">
        <div
          v-if="confirmOpen"
          class="exit-overlay"
          role="dialog"
          aria-modal="true"
          aria-label="关闭窗口确认"
        >
          <div class="exit-bar">
            <h2 class="exit-bar-title">要结束 SilverRoom 吗？</h2>

            <div class="exit-bar-choices" role="radiogroup" aria-label="关闭方式">
              <button
                type="button"
                class="exit-oval"
                :class="{ 'is-on': choice === 'close' }"
                role="radio"
                :aria-checked="choice === 'close'"
                @click="choice = 'close'"
              >
                <span class="i-lucide-power icon-sm" aria-hidden="true" />
                <span>退出程序</span>
              </button>
              <button
                type="button"
                class="exit-oval"
                :class="{ 'is-on': choice === 'hide' }"
                role="radio"
                :aria-checked="choice === 'hide'"
                @click="choice = 'hide'"
              >
                <span class="i-lucide-minus icon-sm" aria-hidden="true" />
                <span>最小化到托盘</span>
              </button>
            </div>

            <n-checkbox v-model:checked="remember" size="small" class="exit-remember">
              下次不再询问
            </n-checkbox>

            <div class="exit-actions">
              <n-button
                ref="confirmBtnRef"
                type="primary"
                size="small"
                class="exit-confirm-btn"
                @click="confirmExit"
              >
                确定
              </n-button>
              <n-button
                size="small"
                class="exit-cancel-btn"
                @click="cancelExit"
              >
                取消
              </n-button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </header>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { NButton, NCheckbox } from 'naive-ui'
import {
  MinimizeWindow,
  HideWindow,
  ToggleMaximizeWindow,
  CloseWindow,
  IsWindowMaximised,
  MoveCursorToWindowPoint
} from '../../../bindings/SilverRoom/internal/service/windowservice'
import { useAppStore, type CloseAction } from '../../stores/App'

const appStore = useAppStore()

const isMaximised = ref(false)
/** 退出确认条是否展开 */
const confirmOpen = ref(false)
/** 本次选择：默认「退出程序」（与参考图主操作顺序、鼠标默认停靠位置一致） */
const choice = ref<Exclude<CloseAction, 'ask'>>('close')
/** 「下次不再询问」：默认不勾，勾了才写入设置 */
const remember = ref(false)
/** 「确定」按钮：自动把系统鼠标指针平滑移过去并聚焦 */
// naive 的组件实例把真实 DOM 挂在 $el 上；用 any 兼容组件实例/DOM 两种形态
const confirmBtnRef = ref<any>(null)

const minimize = async () => {
  try {
    await MinimizeWindow()
  } catch (e) {
    console.error('最小化失败', e)
  }
}

const toggleMaximize = async () => {
  try {
    await ToggleMaximizeWindow()
    isMaximised.value = await IsWindowMaximised()
  } catch (e) {
    console.error('切换最大化失败', e)
  }
}

const quit = async () => {
  try {
    await CloseWindow()
  } catch (e) {
    console.error('关闭失败', e)
  }
}

/** 隐藏到系统托盘：窗口完全不可见，靠托盘图标左键唤回 */
const hideToTray = async () => {
  try {
    await HideWindow()
  } catch (e) {
    console.error('隐藏失败', e)
  }
}

/** 执行某个关闭动作 */
const runAction = (action: Exclude<CloseAction, 'ask'>) => {
  confirmOpen.value = false
  remember.value = false
  switch (action) {
    case 'hide': return void hideToTray()
    case 'close': return void quit()
  }
}

/**
 * 把系统鼠标指针**平滑**移到「确定」按钮中心（用户 2026-12-15 最新口径：
 * 默认选中「退出程序」，鼠标平滑移动到确定上）。
 * 后端按窗口客户区物理尺寸映射坐标，并用 easeOutCubic 分步 SetCursorPos。
 */
async function moveCursorToConfirm() {
  await nextTick()
  requestAnimationFrame(() => {
    const el = (confirmBtnRef.value?.$el ?? confirmBtnRef.value) as HTMLElement | null
    if (!el) return
    const rect = el.getBoundingClientRect()
    const x = rect.left + rect.width / 2
    const y = rect.top + rect.height / 2
    const viewportW = window.innerWidth
    const viewportH = window.innerHeight
    const scale = window.devicePixelRatio || 1
    void MoveCursorToWindowPoint(x, y, viewportW, viewportH, scale).catch((err) => {
      console.error('移动鼠标到确定按钮失败', err)
    })
  })
}

/** 打开退出确认条：默认「退出程序」，聚焦并平滑移动鼠标到「确定」 */
function openExitConfirm() {
  choice.value = 'close'
  remember.value = false
  confirmOpen.value = true
  void nextTick(() => {
    const el = (confirmBtnRef.value?.$el ?? confirmBtnRef.value) as HTMLElement | null
    el?.focus()
  })
  void moveCursorToConfirm()
}

/**
 * 点击 X：
 *   设置为「每次询问」→ 弹出确认条；
 *   已记住选择（设置页或勾选框）→ 直接执行，不再询问。
 */
const handleCloseClick = () => {
  const action = appStore.closeAction
  if (action !== 'ask') {
    runAction(action)
    return
  }
  openExitConfirm()
}

/** 点「确定」：勾了「下次不再询问」就记住本次选择，再执行 */
const confirmExit = () => {
  const action = choice.value
  if (remember.value) appStore.setCloseAction(action)
  runAction(action)
}

/** 点「取消」：关闭确认条，不执行任何动作、不改设置 */
const cancelExit = () => {
  confirmOpen.value = false
  remember.value = false
}

/** Esc 关闭确认条 */
const onKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Escape' && confirmOpen.value) {
    cancelExit()
  }
}

onMounted(async () => {
  try {
    isMaximised.value = await IsWindowMaximised()
  } catch (e) {
    console.error('获取窗口状态失败', e)
  }
  document.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
})
</script>

<style scoped>
/* 关闭按钮要的是「破坏性」语义：hover / 展开时填红 + 反色图标。 */
.titlebar-close:hover,
.titlebar-close.is-open {
  --n-color-hover: var(--color-danger);
  --n-color-pressed: var(--color-danger);
  --n-text-color-hover: var(--color-text-on-danger);
  --n-text-color-pressed: var(--color-text-on-danger);
  --n-text-color: var(--color-text-on-danger);
  --n-color: var(--color-danger);
}

/* ===== 退出确认遮罩 + 全宽长条（2026-12-15 按参考图重排） ===== */
.exit-overlay {
  position: fixed;
  inset: 0;
  z-index: 4000;
  display: flex;
  align-items: center;
  background: color-mix(in srgb, #000 34%, transparent);
  backdrop-filter: blur(10px) saturate(1.1);
  -webkit-backdrop-filter: blur(10px) saturate(1.1);
}

.exit-bar {
  width: 100%;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
  padding: 22px 28px 20px;
  background: color-mix(in srgb, var(--color-bg-card) 90%, transparent);
  border-top: 1px solid var(--color-border);
  border-bottom: 1px solid var(--color-border);
  box-shadow: var(--color-shadow-heavy);
  color: var(--color-text-primary);
}

.exit-bar-title {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  line-height: 1.3;
  letter-spacing: 0.02em;
  color: var(--color-text-primary);
  text-align: center;
}

.exit-bar-choices {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 16px;
}

/* 参考图的椭圆按钮：品牌色描边 + 品牌色文字，跟随明暗主题；选中项填品牌色 */
.exit-oval {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-width: 172px;
  padding: 11px 32px;
  border: 1.5px solid var(--color-primary);
  border-radius: 999px;
  background: color-mix(in srgb, var(--color-primary) 8%, transparent);
  color: var(--color-brand-text);
  font-family: inherit;
  font-size: 15px;
  font-weight: 600;
  line-height: 1.3;
  cursor: pointer;
  user-select: none;
  transition:
    background-color var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter),
    color var(--motion-fast) var(--ease-enter);
}

.exit-oval:hover {
  background: color-mix(in srgb, var(--color-primary) 16%, transparent);
}

.exit-oval:focus-visible {
  outline: 2px solid var(--color-ring);
  outline-offset: 2px;
}

.exit-oval.is-on {
  background: var(--color-primary);
  border-color: var(--color-primary);
  color: var(--color-text-on-brand);
}

.exit-remember {
  margin-top: 0;
}

.exit-confirm-btn {
  flex-shrink: 0;
  min-width: 96px;
}

.exit-actions {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
}

.exit-cancel-btn {
  flex-shrink: 0;
  min-width: 96px;
}

/* 遮罩淡入 */
.exit-veil-enter-active,
.exit-veil-leave-active {
  transition: opacity 0.16s ease;
}

.exit-veil-enter-from,
.exit-veil-leave-to {
  opacity: 0;
}
</style>
