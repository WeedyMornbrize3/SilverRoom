<!-- frontend/src/components/works/WorkActions.vue
     作品详情页的动作区：入库 / 游戏启动按钮（WorkDownloadButton 分体按钮含启动方式下拉）；/works 主区顶部与调试页（/testing）概览块共用。
     状态判断在 WorkDownloadButton 与 stores/metaStore.ts，这里只负责把 props 递下去、把 emit 转发给页面。 -->
<template>
  <div class="flex items-center gap-3 flex-wrap">
    <WorkDownloadButton
      :disabled="disabled"
      :loading="downloading"
      :stored="stored"
      :game-path="monitorPath"
      :game-path-exists="monitorPathExists"
      :launch-path="launchPath"
      :launch-path-exists="launchPathExists"
      :launch-mode="launchMode"
      :steam-source="steamSource"
      :running="running"
      :launching="launching"
      @click="emit('download')"
      @launch="emit('launch')"
      @change-path="emit('changePath')"
      @set-launch-mode="emit('setLaunchMode', $event)"
    />
  </div>
</template>

<script setup lang="ts">
import WorkDownloadButton from './WorkDownloadButton.vue'

withDefaults(
  defineProps<{
    /** 未入库时「入库」按钮是否禁用（没有封面 URL 时不能入库） */
    disabled?: boolean
    downloading?: boolean
    stored?: boolean
    /** 库里记录的游戏程序路径（空 = 还没设置） */
    monitorPath?: string
    /** 记录的 exe 是否还存在（false = 被删除/移走） */
    monitorPathExists?: boolean
    /** 启动程序（launch_path，空 = 跟随监视程序） */
    launchPath?: string
    /** 生效的启动程序是否还存在 */
    launchPathExists?: boolean
    /** 生效的启动方式（Steam 源才有 steam 这个选项） */
    launchMode?: 'steam' | 'exe'
    /** 当前作品是否来自 Steam 源：只有它能选「通过 Steam 启动 / 本地程序启动」 */
    steamSource?: boolean
    /** 游戏是否正在运行 */
    running?: boolean
    /** 正在启动游戏 */
    launching?: boolean
  }>(),
  {
    disabled: false,
    downloading: false,
    stored: false,
    monitorPath: '',
    monitorPathExists: true,
    launchPath: '',
    launchPathExists: true,
    launchMode: 'exe',
    steamSource: false,
    running: false,
    launching: false,
  },
)

const emit = defineEmits<{
  download: []
  launch: []
  changePath: []
  setLaunchMode: [mode: 'steam' | 'exe']
}>()
</script>
