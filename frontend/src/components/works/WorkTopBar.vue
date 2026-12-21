<!-- frontend/src/components/works/WorkTopBar.vue
     作品详情页 hero 下方的那条动作栏（2026-11-24 按用户给的第一张 Steam 页面截图仿制）：
       左：入库 / 游戏启动（+ 启动方式下拉）     ← WorkActions，状态判断仍在 store
       中：库状态 / 入库时间 / 启动方式 / 上次启动时间 / 运行总时长   ← 每组「小图标 + 灰标签 + 亮值」，模仿截图里的
                                                  云状态 / 最后运行日期 / 游戏时间
       右：两颗方形（圆角）图标按钮 —— 重新抓取、打开原始作品页（截图右侧的设置/信息图标位）
     只负责长相与事件转发；请求都在 stores/metaStore.ts。 -->
<template>
  <section class="work-topbar">
    <div class="flex items-center gap-x-5 gap-y-2 flex-wrap min-w-0 flex-1">
      <WorkActions
        :disabled="disabled"
        :downloading="downloading"
        :stored="stored"
        :game-path="gamePath"
        :game-path-exists="gamePathExists"
        :launch-mode="launchMode"
        :steam-source="steamSource"
        :running="running"
        :launching="launching"
        @download="emit('download')"
        @launch="emit('launch')"
        @change-path="emit('changePath')"
        @set-launch-mode="emit('setLaunchMode', $event)"
      />

      <!-- 2026-12-19 Hikarinagi 改版：库状态 / 入库时间 / 启动方式 / 上次启动 / 运行总时长
           全部移到左窄栏的「游玩与库信息」表；这条动作栏只留动作按钮与右侧图标。 -->
    </div>

    <div class="flex items-center gap-2 shrink-0">
      <!-- 2026-12-21 用户 B 组：「work界面添加打开游戏存档界面btn」。
           有可用存档 → 直接打开文件夹；没有 → 由 WorksPage 弹出存档管理（重新搜索/手动选路径）。 -->
      <n-tooltip trigger="hover">
        <template #trigger>
          <span class="work-topbar-icon">
            <n-button
              quaternary
              circle
              size="small"
              :disabled="!stored"
              aria-label="打开游戏存档"
              @click="emit('openSave')"
            >
              <template #icon>
                <span class="i-lucide-save icon-sm" aria-hidden="true" />
              </template>
            </n-button>
          </span>
        </template>
        打开游戏存档
      </n-tooltip>

      <n-tooltip trigger="hover">
        <template #trigger>
          <span class="work-topbar-icon">
            <n-button
              quaternary
              circle
              size="small"
              :disabled="!stored"
              aria-label="打开游戏所在文件夹"
              @click="emit('openFolder')"
            >
              <template #icon>
                <span class="i-lucide-folder-open icon-sm" aria-hidden="true" />
              </template>
            </n-button>
          </span>
        </template>
        打开游戏所在文件夹
      </n-tooltip>

      <n-tooltip trigger="hover">
        <template #trigger>
          <span class="work-topbar-icon">
            <n-button
              quaternary
              circle
              size="small"
              :loading="loading"
              :disabled="loading"
              aria-label="重新抓取元数据"
              @click="emit('refetch')"
            >
              <template #icon>
                <span class="i-lucide-refresh-cw icon-sm" aria-hidden="true" />
              </template>
            </n-button>
          </span>
        </template>
        重新抓取元数据
      </n-tooltip>

      <n-tooltip v-if="sourceUrl" trigger="hover">
        <template #trigger>
          <span class="work-topbar-icon">
            <n-button
              quaternary
              circle
              size="small"
              tag="a"
              :href="sourceUrl"
              target="_blank"
              rel="noreferrer noopener"
              :aria-label="sourceLinkLabel"
            >
              <template #icon>
                <span class="i-lucide-external-link icon-sm" aria-hidden="true" />
              </template>
            </n-button>
          </span>
        </template>
        {{ sourceLinkLabel }}
      </n-tooltip>

    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NButton, NTooltip } from 'naive-ui'
import WorkActions from './WorkActions.vue'

const props = withDefaults(
  defineProps<{
    /** 未入库时「入库」按钮是否禁用（没有封面 URL 时不能入库） */
    disabled?: boolean
    downloading?: boolean
    stored?: boolean
    gamePath?: string
    gamePathExists?: boolean
    launchMode?: 'steam' | 'exe'
    steamSource?: boolean
    running?: boolean
    launching?: boolean
    /** 正在重新抓取元数据（图标按钮转圈） */
    loading?: boolean
    /** 原始作品页链接（空 = 不显示那颗图标按钮） */
    sourceUrl?: string
    /** 来源名称（DLsite / Steam），只用在图标的提示文案里 */
    sourceLabel?: string
  }>(),
  {
    disabled: false,
    downloading: false,
    stored: false,
    gamePath: '',
    gamePathExists: true,
    launchMode: 'exe',
    steamSource: false,
    running: false,
    launching: false,
    loading: false,
    sourceUrl: '',
    sourceLabel: '',
  },
)

const emit = defineEmits<{
  download: []
  launch: []
  changePath: []
  setLaunchMode: [mode: 'steam' | 'exe']
  refetch: []
  openFolder: []
  openSave: []
}>()

const sourceLinkLabel = computed(() =>
  props.sourceLabel ? `打开 ${props.sourceLabel} 原始页面` : '打开原始页面',
)
</script>

<style scoped>
/* 动作栏本体（「启动所在卡片」）：玻璃效果开启时 65% 半透明底，让内容下方唯一那张遮罩透出来
   （80% 时遮罩那 12% 的透光几乎看不出来，用户反馈「没有透明效果」）。
   2026-11-28 起由父组件的 glass 控制：关掉玻璃效果（浅色默认）时用卡片实色底，
   不铺自己的遮罩、不用 backdrop-filter；按钮等 UI 控件自身始终不透明。 */
.work-topbar {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
  padding: 10px 14px;
  overflow: hidden;
  border: 1px solid color-mix(in srgb, var(--color-border) 82%, transparent);
  border-radius: 0;
  background: var(--color-bg-card);
}

/* 按钮组与状态组之间的竖线 */
.work-topbar-sep {
  width: 1px;
  height: 26px;
  flex-shrink: 0;
  background: var(--color-border-light);
}

/* 右侧图标按钮：截图里是浅色圆角方块（不是圆形），所以外面套一层带底色的方框，
   内部按钮仍是 naive 的 quaternary（悬停才浮出底色），两种状态的层次不打架。 */
.work-topbar-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
}

.work-topbar-stats {
  display: flex;
  align-items: center;
  gap: 22px;
  flex-wrap: wrap;
  margin: 0;
}

/* 一组状态：小图标 + 上下两行（灰标签 / 亮值），与截图的「云状态 / 已是最新」同构 */
.work-topbar-stat {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.work-topbar-label {
  margin: 0;
  font-size: 11px;
  line-height: 1.3;
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.work-topbar-value {
  margin: 0;
  font-size: 13px;
  line-height: 1.4;
  color: var(--color-text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
