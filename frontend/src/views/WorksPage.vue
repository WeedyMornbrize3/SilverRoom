<!-- frontend/src/views/WorksPage.vue
     作品库（/works）：只展示「一个作品的信息」。
     入口：游戏库（/library）里点封面（点谁就 loadById 谁，走缓存优先）；侧栏没有入口。
     搜索不在这页 —— 入口在游戏库顶栏的「添加游戏」（居中弹窗，见 LibraryPage.vue）。

     排版（2026-11-24 按 Steam 页面截图重排；2026-12-02 再去掉外层容器与两侧 Split）：
       ┌ hero 大背景图（本机 Steam librarycache 的 hero 图 / DLsite 第二张预览图）
       │   左下：源·社团·发售日·形式·评分 + 作品名 + 标签；右下：竖版封面
       ├ 动作栏（MetaWorkTopBar）：入库/启动 + 启动方式 + 库状态/入库时间/启动方式/上次启动时间/运行总时长 + 右侧图标
       ├ 下划线 tab：作品信息 / 游戏统计 / 编辑
       │   2026-12-02 用户「启动配置 评价去除」：那两个 tab 已删，
       │   评分/评价数并进「游戏统计」，启动方式仍由动作栏的「游戏启动」下拉切换。
       └ 各 tab 面板（左元数据+Outline / 右上简介+右下短评｜评分+统计｜元数据表单+标签）
     原来的左信息栏（MetaWorkSidebar）已删除：可展示的字段并进 hero 小字与各 tab。
     与调试页（views/test.vue → MetaApiTestCard.vue）共用 stores/metaStore.ts 与 components/meta/*。 -->
<template>
  <!-- frontend/src/views/WorksPage.vue
       2026-12-19 Hikarinagi 参考式改版（按用户确认口径）：
         · hero 全幅叠层（MetaWorkHero）：左社团/大标题/原名/元数据/大评分/胶囊按钮行 + 截图缩略图，右 2:3 竖版封面；
         · hero 之后是吸顶子导航（迷你封面 + 标题/评分 + 下划线 tab 条「作品信息 / 游戏统计 / 编辑」+ 游玩状态胶囊）；
         · 整页滚动；下方两栏：左窄栏（作品信息 / 库与游玩 / 标签 / 同社团 / 制作信息·发行版本·关联作品，sticky 跟随）
           + 右主栏（当前 tab 的内容卡片）；
         · 所有既有按钮逻辑保留；收藏为占位按钮（后端 GetFavorite/SetFavorite 空接口已留）；
         · 上滑铺满功能已按用户要求整块去除。 -->
  <div class="works-page w-full h-full min-h-0 flex flex-col" :style="dynamicStyle">
    <div
      ref="scrollEl"
      class="work-scroll h-full min-h-0 overflow-y-auto overflow-x-hidden select-text"
    >
      <template v-if="meta.work">
        <!-- hero（内含 #actions 动作栏，动作栏是 hero 底部按钮行） -->
        <div class="work-glass">
          <MetaWorkHero
            :work="meta.work"
            :background-src="meta.heroSrc"
            :cover-src="coverSrc"
            :source-label="sourceLabel"
            :source="meta.source"
            :stored="meta.stored"
            :play-status="meta.playStatus"
            :play-status-saving="meta.playStatusSaving"
            :subtitle="heroSubtitle"
            :rating="heroRating"
            :rating-count-text="heroRatingCountText"
            :steam-review-text="steamReviewText"
            :last-launch-text="lastLaunchText"
            :play-time-text="playTimeText"
            @palette="applyWorkPalette"
            @set-play-status="meta.setPlayStatus"
            @back="goLibrary"
            @hero-context-menu="openHeroMenu"
          >
            <template #actions>
              <MetaWorkTopBar
                :disabled="!meta.work.coverUrl"
                :downloading="meta.downloading"
                :stored="meta.stored"
                :game-path="meta.gamePath"
                :game-path-exists="meta.gamePathExists"
                :launch-mode="meta.effectiveLaunchMode"
                :steam-source="meta.source === 'steam'"
                :running="meta.gameRunning"
                :launching="meta.launching"
                :loading="meta.loading"
                :source-url="meta.work.sourceUrl ?? ''"
                :source-label="sourceLabel"
                @download="handleStoreIn"
                @launch="handleLaunch"
                @change-path="meta.changeGamePath"
                @set-launch-mode="meta.setGameLaunchMode"
                @refetch="refetch"
                @open-folder="handleOpenGameFolder"
              />
              <!-- 收藏占位按钮（2026-12-19 用户「收藏功能未来会加 留下 api 空接口 未来实现」）：
                   后端 LibraryService.GetFavorite / SetFavorite 空方法已留；这里先 toast 提示。 -->
              <n-tooltip trigger="hover">
                <template #trigger>
                  <n-button
                    class="work-fav-btn"
                    secondary
                    round
                    :disabled="!meta.stored"
                    aria-label="收藏（即将支持）"
                    @click="handleFavoritePlaceholder"
                  >
                    <template #icon>
                      <span class="i-lucide-star icon-sm" aria-hidden="true" />
                    </template>
                    收藏
                  </n-button>
                </template>
                收藏功能开发中
              </n-tooltip>
            </template>
          </MetaWorkHero>
        </div>

        <!-- 吸顶子导航 + 下方两栏 -->
        <div class="work-tabs-wrap">
          <div class="work-subnav">
            <div class="work-subnav-inner">
              <!-- 2026-12-19 用户：「tab左侧的小图加文字描述去除 移动到stats界面最长游戏时长排名使用」——
                   原迷你封面 + 作品名 + ★评分·社团 整块已移除，吸顶 tab 条只剩三个 tab。 -->
              <nav class="work-subnav-tabs" role="tablist" aria-label="作品详情分栏">
                <button
                  v-for="tab in WORK_TABS"
                  :key="tab.value"
                  type="button"
                  role="tab"
                  class="work-tab-btn"
                  :class="{ 'work-tab-btn--on': activeTab === tab.value }"
                  :aria-selected="activeTab === tab.value"
                  @click="switchTab(tab.value)"
                >
                  {{ tab.label }}
                </button>
              </nav>
              <!-- 2026-12-19 用户：吸顶 tab 条右侧的状态徽章与 hero 右上角的状态徽章功能重复，已去除 -->
            </div>
          </div>

          <div class="work-below" :class="{ 'work-below--info': activeTab === 'info' }">
            <!-- 左窄栏：作品信息 / 库与游玩 / 标签 / 同社团 / 制作信息（发行版本·制作人员·关联作品） -->
            <!-- 2026-12-19 用户：「左侧作品信息栏只保留在作品信息 tab 内 不出现在编辑游戏统计 tab 内」 -->
            <aside v-if="activeTab === 'info'" class="work-side" aria-label="作品信息与制作信息">
              <section class="work-side-card">
                <h2 class="work-side-title">作品信息</h2>
                <dl v-if="infoRows.length" class="work-info-table">
                  <template v-for="row in infoRows" :key="row.label">
                    <dt>{{ row.label }}</dt>
                    <dd>{{ row.value }}</dd>
                  </template>
                </dl>
                <dl v-if="rightFacts.length" class="work-info-table work-info-table--facts">
                  <template v-for="row in rightFacts" :key="row.label">
                    <dt>{{ row.label }}</dt>
                    <dd>{{ row.value }}</dd>
                  </template>
                </dl>
                <div class="work-info-foot">
                  <code class="font-mono">{{ meta.work.id }}</code>
                  <span v-if="savedDateText">入库时间：{{ savedDateText }}</span>
                  <n-tag v-if="meta.cached" size="small" :bordered="true">本地缓存</n-tag>
                </div>
                <n-button
                  v-if="meta.work.sourceUrl"
                  size="small"
                  round
                  tag="a"
                  :href="meta.work.sourceUrl"
                  target="_blank"
                  rel="noreferrer noopener"
                  class="work-info-open-btn"
                >
                  <template #icon>
                    <span class="i-lucide-external-link icon-xs" aria-hidden="true" />
                  </template>
                  <span class="work-info-open-label">
                    <span>打开</span>
                    <SourceIcon :source="meta.source" :size="14" />
                    <span>{{ sourceLabel }}作品页</span>
                  </span>
                </n-button>
              </section>

              <section v-if="statusRows.length" class="work-side-card">
                <h2 class="work-side-title">库与游玩</h2>
                <dl class="work-info-table">
                  <template v-for="row in statusRows" :key="row.label">
                    <dt>{{ row.label }}</dt>
                    <dd>{{ row.value }}</dd>
                  </template>
                </dl>
              </section>

              <section class="work-side-card">
                <div class="work-side-head">
                  <h2 class="work-side-title">标签</h2>
                  <n-button
                    v-if="meta.stored"
                    text
                    size="tiny"
                    title="在「编辑」里增删标签"
                    @click="switchTab('edit')"
                  >
                    <template #icon>
                      <span class="i-lucide-plus icon-xs" aria-hidden="true" />
                    </template>
                  </n-button>
                </div>
                <MetaTags v-if="meta.tagList.length" :tags="meta.tagList" :limit="app.tagLimit" />
                <p v-else class="m-0 text-[11px] text-tertiary">还没有标签</p>
              </section>

              <section v-if="sameMakerWorks.length" class="work-side-card">
                <div class="work-side-head">
                  <h2 class="work-side-title">同社团作品</h2>
                  <span class="text-[11px] text-tertiary">共 {{ sameMakerWorks.length }}</span>
                </div>
                <ul class="work-info-same">
                  <li v-for="item in sameMakerWorks" :key="`${item.source}:${item.workId}`">
                    <n-button text size="tiny" class="work-info-same-link" @click="openWork(item)">
                      <span class="truncate">{{ item.name }}</span>
                      <span class="work-info-same-year">{{ yearOf(item.releaseDate) }}</span>
                    </n-button>
                  </li>
                </ul>
              </section>

              <!-- VNDB 制作信息：发行版本 / 制作人员 / 关联作品（全部放左窄栏） -->
              <section v-if="vndbAvailable" class="work-side-card">
                <h2 class="work-side-title">制作信息</h2>
                <MetaVndbDetails
                  :vn="meta.work.vndb!"
                  :releases="meta.work.vndbReleases"
                  :characters="meta.work.vndbCharacters"
                  :sections="['releases', 'staff', 'relations']"
                  @open="openVndbRelation"
                />
              </section>
            </aside>

            <!-- 右主栏：当前 tab 的内容卡片 -->
            <main class="work-main">
              <!-- ① 作品信息 -->
              <div v-if="activeTab === 'info'" class="work-panel" role="tabpanel" aria-label="作品信息">
                <section class="work-card work-info-section">
                  <div class="work-info-section-head">
                    <h2 class="work-info-heading">简介</h2>
                    <!-- 评分区：我的评价（可点）+ 网上评分（只读） -->
                    <div class="work-info-ratings">
                      <div
                        class="work-info-rating-group work-info-rating-group--mine"
                        :aria-label="`我的评价 ${meta.userRating} 星`"
                      >
                        <span class="work-info-rating-label">我的评价</span>
                        <MetaRatingStars
                          :value="meta.userRating"
                          interactive
                          :disabled="!meta.stored || meta.userRatingSaving"
                          :size="15"
                          @update:value="meta.setUserRating"
                        />
                        <span
                          v-if="meta.userRating > 0"
                          class="work-info-rating-text"
                        >{{ meta.userRating }}<span class="text-[11px] text-tertiary"> / 5</span></span>
                        <span v-else class="work-info-rating-text work-info-rating-text--empty">未评</span>
                      </div>

                      <span class="work-info-ratings-sep" aria-hidden="true" />

                      <div
                        class="work-info-rating-group"
                        :aria-label="`网上评分 ${ratingStars} / 5`"
                      >
                        <span class="work-info-rating-label">网上评分</span>
                        <MetaRatingStars :value="ratingStars" :size="14" />
                        <span v-if="hasRating" class="work-info-rating-text">
                          {{ ratingStars }}<span class="text-[11px] text-tertiary"> / 5</span><span
                            v-if="hasRatingCount"
                            class="text-[11px] text-tertiary"
                          > · {{ ratingCountText }}</span>
                        </span>
                        <span v-else class="work-info-rating-text work-info-rating-text--empty">暂无评分</span>
                        <span v-if="steamReviewText" class="text-[11px] text-tertiary">{{ steamReviewText }}</span>
                      </div>
                    </div>
                    <n-button
                      v-if="summaryExpandable"
                      text
                      size="tiny"
                      type="primary"
                      @click="summaryOpen = !summaryOpen"
                    >
                      {{ summaryOpen ? '收起' : '展开' }}
                    </n-button>
                  </div>
                  <p
                    v-if="meta.work.summary"
                    class="work-info-text"
                    :class="{ 'work-info-text--clamped': !summaryOpen }"
                  >{{ meta.work.summary }}</p>
                  <p v-else class="m-0 text-xs text-tertiary">
                    这个作品还没有简介 —— 点动作栏右侧的刷新图标重新抓取，或在「编辑」里手写。
                  </p>
                </section>

                <section v-if="meta.work.outline?.length" class="work-card work-info-section">
                  <div class="work-info-section-head">
                    <h2 class="work-info-heading">作品信息表 <span class="work-info-count">{{ meta.work.outline.length }}</span></h2>
                  </div>
                  <MetaKeyValueList :rows="meta.work.outline" plain />
                </section>

                <section class="work-card work-info-section">
                  <div class="work-info-section-head">
                    <h2 class="work-info-heading">短评 <span class="work-info-count">{{ reviewText ? reviewText.length : 0 }}</span></h2>
                    <n-button
                      v-if="meta.stored"
                      text
                      size="tiny"
                      type="primary"
                      @click="switchTab('edit')"
                    >
                      写短评
                    </n-button>
                  </div>
                  <p v-if="reviewText" class="work-review-text">{{ reviewText }}</p>
                  <p v-else class="m-0 text-xs text-tertiary">
                    还没有短评 —— 点「写短评」在编辑页写一句自己的评价，会存在作品自己的记录上
                    （重新抓取元数据不会覆盖它）。
                  </p>
                </section>

                <!-- VNDB 出场角色：主栏 -->
                <section
                  v-if="vndbAvailable && (meta.work.vndbCharacters?.length ?? 0) > 0"
                  class="work-card work-info-section"
                >
                  <div class="work-info-section-head">
                    <h2 class="work-info-heading">出场角色 <span class="work-info-count">{{ meta.work.vndbCharacters?.length ?? 0 }}</span></h2>
                  </div>
                  <MetaVndbDetails
                    :vn="meta.work.vndb!"
                    :characters="meta.work.vndbCharacters"
                    :sections="['characters']"
                    @open="openVndbRelation"
                  />
                </section>
              </div>

              <!-- ② 游戏统计 -->
              <div v-else-if="activeTab === 'stats'" class="work-panel work-panel--stats" role="tabpanel" aria-label="游戏统计">
                <MetaWorkPlayStats :work-id="meta.work.id" :source="meta.source" />
              </div>

              <!-- ③ 编辑：元数据表单 + 标签（都先改草稿，点各自的「保存」才写库） -->
              <div v-else class="work-panel" role="tabpanel" aria-label="编辑">
                <n-card size="small">
                  <MetaWorkEditorForm />
                </n-card>
                <n-card size="small">
                  <MetaTagEditor />
                </n-card>
                <p class="m-0 text-xs text-tertiary">
                  元数据与标签都是「改完点保存」才写库：元数据走打补丁（只提交改过的字段），
                  标签整份覆盖；清空某项输入框保存后，raw_json 与库里对应的列会一起清掉。
                  想重新抓取原站数据用动作栏右侧的刷新图标（抓取只读，不会覆盖这里的修改）。
                </p>
              </div>
            </main>
          </div>
        </div>
      </template>

      <!-- 正在读取作品：骨架屏占位 -->
      <div v-else-if="meta.loading" class="flex flex-col gap-3 p-4" aria-busy="true">
        <n-skeleton height="420px" :sharp="false" />
        <n-skeleton height="56px" :sharp="false" />
        <n-skeleton height="220px" :sharp="false" />
      </div>

      <MetaEmptyState
        v-else
        icon="i-lucide-inbox"
        title="还没有选中作品"
        hint="去「游戏库」点一张封面进来，或在那里用「添加游戏」添加新作品。"
      />
    </div>

    <!-- hero 右键菜单：只包含「更改 hero 图像」 -->
    <n-dropdown
      :show="heroMenu.show"
      :x="heroMenu.x"
      :y="heroMenu.y"
      trigger="manual"
      placement="bottom-start"
      :options="heroMenuOptions"
      :render-label="renderRichDropdownRow"
      @select="onHeroMenuSelect"
      @clickoutside="closeHeroMenu"
    />

    <WorkImageConfirmModal
      v-model:show="heroImageOpen"
      :path="heroPickPath"
      kind="hero"
      :saving="heroImageSaving"
      @confirm="applyHeroImageChange"
    />

    <!-- 裁剪 hero 大图（2026-12-19 需求③）：右键菜单入口，复用共享裁剪弹窗 -->
    <WorkImageCropModal
      v-model:show="heroCropOpen"
      kind="hero"
      :src="heroCropSrc"
      :saving="heroCropSaving"
      :original-src="heroCropOriginalSrc"
      @confirm="applyHeroCrop"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  NButton,
  NCard,
  NDropdown,
  NSkeleton,
  NTag,
  NTooltip,
} from 'naive-ui'
import { useMetaStore } from '../stores/metaStore'
import { gameApi } from '../services/gameService'
import { libraryApi } from '../services/libraryService'
import { sourceLabelOf } from '../services/sources'
import { toastError, toastSuccess, toastWarning } from '../utils/toast'
import { richOption, renderRichDropdownRow } from '../utils/dropdownMenu'
import { useLibraryStore } from '../stores/libraryStore'
import { useAppStore } from '../stores/App'
import { useGameStatusPolling } from '../composables/useGameStatusPolling'
import MetaEmptyState from '../components/meta/MetaEmptyState.vue'
import MetaKeyValueList from '../components/meta/MetaKeyValueList.vue'
import MetaRatingStars from '../components/meta/MetaRatingStars.vue'
import MetaTagEditor from '../components/meta/MetaTagEditor.vue'
import MetaTags from '../components/meta/MetaTags.vue'
import MetaWorkEditorForm from '../components/meta/MetaWorkEditorForm.vue'
import MetaWorkHero from '../components/meta/MetaWorkHero.vue'
import MetaWorkPlayStats from '../components/meta/MetaWorkPlayStats.vue'
import MetaWorkTopBar from '../components/meta/MetaWorkTopBar.vue'
import MetaVndbDetails from '../components/meta/MetaVndbDetails.vue'
import WorkImageConfirmModal from '../components/meta/WorkImageConfirmModal.vue'
import WorkImageCropModal from '../components/meta/WorkImageCropModal.vue'
import SourceIcon from '../components/ui/SourceIcon.vue'

// 状态与请求全在 store 里；本页面只做排布。
const router = useRouter()
const meta = useMetaStore()
const library = useLibraryStore()
const app = useAppStore()

/**
 * 当前选中的 tab（仿截图二的下划线切换）。
 * 默认落在「作品信息」而不是「游戏统计」：从游戏库点封面进来时，第一眼想看的是简介与元数据。
 */
const activeTab = ref('info')
/** 吸顶子导航的 tab 条（顺序与旧下划线 tab 一致；用户要求「保留 tab 条」） */
const WORK_TABS = [
  { value: 'info', label: '作品信息' },
  { value: 'stats', label: '游戏统计' },
  { value: 'edit', label: '编辑' },
] as const

/**
 * 切换 tab：保持当前滚动位置（2026-12-19 用户「切换游戏数据tab时 z轴会强制拉到最高」）。
 *
 * 实测：从作品信息切到游戏统计/编辑时，.work-scroll 的 scrollTop 会从 300 被重置为 0。
 * 原因是旧面板卸载、新面板的子树在挂载阶段（尚未插入文档时）有组件读取布局，
 * 浏览器按「只剩 hero + tab 条」的塌缩高度把 scrollTop 夹回 0，随后新面板插入也回不去。
 * 所以切 tab 前先记住位置，DOM 更新后写回去（rAF 再兜一次，避免首帧又被布局夹掉）。
 */
function switchTab(next: (typeof WORK_TABS)[number]['value']) {
  if (activeTab.value === next) return
  const top = scrollEl.value?.scrollTop ?? 0
  activeTab.value = next
  const restore = () => {
    const el = scrollEl.value
    if (!el) return
    // 新 tab 内容比原位置短时交给浏览器夹到最大值，不超过它自己的上限
    el.scrollTop = Math.min(top, Math.max(0, el.scrollHeight - el.clientHeight))
  }
  void nextTick(() => {
    restore()
    requestAnimationFrame(restore)
  })
}

/* 2026-12-02 用户「work界面全屏显示 不在外套容器」：
   原来这一整块是「左右两侧 1px 面板分割」的宽度计算（外层切左留白、内层切右留白）。
   嵌套 n-split 已从模板移除，所以这一块连同 measureSplits / watchSplitHost 一起删掉；
   app store 的 worksSplitLeft / worksSplitRight 保留（旧值只是不再参与布局）。 */

/** 来源名称：hero 的小字与「打开 xxx 作品页」按钮都用它 */
const sourceLabel = computed(() => sourceLabelOf(meta.source))

/* ===== Hikarinagi 式动态配色（2026-12-19 用户：「work去除玻璃反色 改用hikarinagi的动态配色
   遮罩使用现有主题色统一色调」）=====
   · 去掉玻璃效果（不再渲染 .work-page-ambient 模糊底、不再有半透明卡片 / glassOn 开关）；
   · 动态配色：从当前 hero 图取平均色 → 保留色相、提高饱和度并把亮度夹到安全区，
     得到 --work-dyn-base；页面底色 / 卡片底色 / 边框由它与**当前主题色**混出来：
       --work-dyn-bg     = base 12% + var(--color-bg-primary)
       --work-dyn-card   = base 8%  + var(--color-bg-card)
       --work-dyn-border = base 20% + var(--color-border-light)
     明暗/四色主题切换时仍跟主题走，只带一层当前作品画面的色调；
   · 遮罩（hero 的渐变）改用现有主题色 var(--color-bg-primary) 做半透明叠加统一色调。 */
const workPalette = ref<{ r: number; g: number; b: number } | null>(null)

/** rgb → 动态主色：保留图片色相，饱和度至少 0.42，亮度夹在 0.34–0.52（与主题混色后不发灰/不刺眼） */
function dynamicAccentOf(rgb: { r: number; g: number; b: number }): string {
  const r = rgb.r / 255
  const g = rgb.g / 255
  const b = rgb.b / 255
  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  const l = (max + min) / 2
  const d = max - min
  let h = 0
  let s = 0
  if (d > 0) {
    s = l > 0.5 ? d / (2 - max - min) : d / (max + min)
    if (max === r) h = (g - b) / d + (g < b ? 6 : 0)
    else if (max === g) h = (b - r) / d + 2
    else h = (r - g) / d + 4
    h /= 6
  }
  s = Math.min(0.85, Math.max(0.42, s))
  const nl = Math.min(0.52, Math.max(0.34, l))
  const hue2rgb = (p: number, q: number, t: number): number => {
    let x = t
    if (x < 0) x += 1
    if (x > 1) x -= 1
    if (x < 1 / 6) return p + (q - p) * 6 * x
    if (x < 1 / 2) return q
    if (x < 2 / 3) return p + (q - p) * (2 / 3 - x) * 6
    return p
  }
  let rr: number
  let gg: number
  let bb: number
  if (s === 0) {
    rr = gg = bb = nl
  } else {
    const q = nl < 0.5 ? nl * (1 + s) : nl + s - nl * s
    const p = 2 * nl - q
    rr = hue2rgb(p, q, h + 1 / 3)
    gg = hue2rgb(p, q, h)
    bb = hue2rgb(p, q, h - 1 / 3)
  }
  return `rgb(${Math.round(rr * 255)}, ${Math.round(gg * 255)}, ${Math.round(bb * 255)})`
}

const dynamicStyle = computed<Record<string, string>>(() => {
  const p = workPalette.value
  if (!p) return {}
  // 太暗/近黑的平均色没有色相意义：交回主题色
  if (p.r + p.g + p.b < 36) return {}
  const base = dynamicAccentOf(p)
  const style: Record<string, string> = {
    '--work-dyn-base': base,
    '--work-dyn-bg': `color-mix(in srgb, ${base} 12%, var(--color-bg-primary))`,
    '--work-dyn-card': `color-mix(in srgb, ${base} 8%, var(--color-bg-card))`,
    '--work-dyn-border': `color-mix(in srgb, ${base} 20%, var(--color-border-light))`,
  }
  return style
})

/** MetaWorkHero 取到 hero 图平均色后回调（null = 没图/取色失败，回退主题色） */
function applyWorkPalette(rgb: { r: number; g: number; b: number } | null) {
  workPalette.value = rgb
}

/**
 * hero 左上角「返回」：回游戏库（用户 2026-11-28）。
 * 用 push('/library') 而不是 router.back()：这页可能来自添加游戏弹窗、也可能直接从
 * hash 进来，back 会退到不确定的位置；游戏库是这一页唯一的"上一级"。
 */
function goLibrary() {
  void router.push('/library')
}

// ===== hero 右键：只包含「更改 hero 图像」 =====
const heroMenu = ref({ show: false, x: 0, y: 0 })
const heroMenuOptions = [
  richOption({
    key: 'hero',
    label: '更改 hero 图像',
    description: '选择一张本地图片替换当前作品的背景大图',
    menuIcon: 'i-lucide-image',
  }),
  richOption({
    key: 'crop-hero',
    label: '裁剪 hero 图像',
    description: '对当前 hero 大图进行裁剪（原图会备份到 covers/）',
    menuIcon: 'i-lucide-crop',
  }),
]

function openHeroMenu(x: number, y: number) {
  heroMenu.value = { show: true, x, y }
}

function closeHeroMenu() {
  heroMenu.value.show = false
}

function onHeroMenuSelect(key: string | number) {
  closeHeroMenu()
  if (key === 'hero') void startHeroImageChange()
  if (key === 'crop-hero') void startHeroCrop()
}

const heroImageOpen = ref(false)
const heroPickPath = ref('')
const heroImageSaving = ref(false)
const heroCropOpen = ref(false)
const heroCropSrc = ref('')
const heroCropSaving = ref(false)
const heroCropOriginalSrc = ref('')

/** 选图 → 三选一确认（保存到 covers/ / 仅使用路径 / 取消） */
async function startHeroImageChange() {
  const current = meta.work
  if (!current || !meta.stored || heroImageSaving.value) return
  let picked = ''
  try {
    picked = await libraryApi.pickImageFile(`选择「${current.name}」的 hero 图像`)
  } catch (err) {
    toastError('打开图片选择框失败', {
      description: err instanceof Error ? err.message : String(err),
    })
    return
  }
  if (!picked) return
  heroPickPath.value = picked
  heroImageOpen.value = true
}

async function applyHeroImageChange(copyInto: boolean) {
  const path = heroPickPath.value.trim()
  if (!path || heroImageSaving.value) return
  heroImageSaving.value = true
  try {
    const ok = await meta.setWorkImage('hero', path, copyInto)
    if (ok) heroImageOpen.value = false
  } finally {
    heroImageSaving.value = false
  }
}

/**
 * 右键「裁剪 hero 图像」：优先拿后端保存的原图备份（.orig）作为裁剪源
 * （2026-12-19 用户「裁剪添加使用原图裁剪」）；没有备份时后端会返回当前本地图，
 * 再没有才用页面正在显示的 heroSrc 兜底。
 */
async function startHeroCrop() {
  const current = meta.work
  if (!current || !meta.stored || heroCropSaving.value) return
  let currentSrc = meta.heroSrc
  let originalSrc = ''
  try {
    const source = await libraryApi.workImageCropSource(current.id, 'hero', meta.source)
    if (source.currentUrl) currentSrc = source.currentUrl
    originalSrc = source.originalUrl
  } catch {
    // 取原图失败就退回当前显示图，不阻塞裁剪
  }
  if (meta.work?.id !== current.id) return
  if (!currentSrc && !originalSrc) {
    toastWarning('当前没有可裁剪的 hero 图像', { description: '先用「更改 hero 图像」选一张图' })
    return
  }
  heroCropSrc.value = currentSrc
  heroCropOriginalSrc.value = originalSrc
  heroCropOpen.value = true
}

/** 裁剪确认：新图写入 covers/ 并替换指针（原图由后端备份为 .orig） */
async function applyHeroCrop(dataUrl: string) {
  if (heroCropSaving.value) return
  heroCropSaving.value = true
  try {
    const ok = await meta.setWorkImageData('hero', dataUrl)
    if (ok) heroCropOpen.value = false
  } finally {
    heroCropSaving.value = false
  }
}

watch(
  () => meta.work?.id,
  () => {
    closeHeroMenu()
    heroImageOpen.value = false
    heroPickPath.value = ''
    heroCropOpen.value = false
    heroCropSrc.value = ''
    heroCropOriginalSrc.value = ''
  },
)

// ===== 打开游戏文件夹 =====
/**
 * 打开这个作品在资源管理器里的文件夹：
 *   找不到（没记位置 / manifest 找不到 / 文件夹不在）→ 提示原因并引导选一次 exe，
 *   记录完成后重新打开。
 */
async function handleOpenGameFolder() {
  const current = meta.work
  if (!current || !meta.stored) return
  try {
    let result = await gameApi.openGameFolder(current.id, meta.source)
    if (result.missing) {
      toastWarning('未找到游戏文件夹', { description: result.message || undefined })
      const picked = await gameApi.pickExecutable(`选择「${current.name}」的游戏程序`)
      if (!picked) return
      await gameApi.setPath(current.id, picked, meta.source)
      void meta.refreshGameStatus()
      result = await gameApi.openGameFolder(current.id, meta.source)
    }
    if (!result.opened) {
      toastError('打开游戏文件夹失败', { description: result.message || undefined })
      return
    }
    toastSuccess('已打开游戏文件夹', { description: result.folder })
  } catch (err) {
    toastError('打开游戏文件夹失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

/** 点击 VNDB 关联作品：加载对应 VNDB 条目并留在 /works 查看 */
function openVndbRelation(id: string) {
  if (!id) return
  void meta.loadById(id, false, 'vndb')
}

/**
 * hero 右侧的竖版小图：**优先用游戏库卡片那张本地封面**（用户要求）。
 * 2026-12-18 起不再直接挂远程 coverUrl：本地封面缺失时后端 CoverDataURL 已经会用
 * 本地 hero（数据源截图）居中裁成 2:3 顶上；都没有才显示占位图，避免图床慢时空白。
 */
const coverSrc = computed(() => {
  const work = meta.work
  if (!work) return ''
  return library.coverFor({ source: meta.source, workId: work.id })
})

/** hero 副标题（原名 / 系列名）：VNDB 的 alttitle / title（与主标题不同时）优先，其次系列 */
const heroSubtitle = computed(() => {
  const work = meta.work
  if (!work) return ''
  const vn = work.vndb
  const alt = (vn?.alttitle ?? '').trim()
  if (alt && alt !== work.name.trim()) return alt
  const title = (vn?.title ?? '').trim()
  if (title && title !== work.name.trim()) return title
  return (work.series ?? '').trim()
})

/** 是否有 VNDB 附加区块（主源是 VNDB，或 Steam/DLsite 作品由 VNDB 补缺时也带这些键） */
const vndbAvailable = computed(() => Boolean(meta.work?.vndb))

/* ===== 作品信息页（2026-12-02 按用户给的 VNDB 风格截图重排）=====
   左栏 = 信息表 / 标签 / 同社团作品，中栏 = 简介 + 作品信息表 + 短评，
   右栏 = 评分 + 发售与容量等事实 + 原始页面入口。
   下面几个 computed 只是把 meta.work 拆成这三栏各自要的形状，
   不做任何请求 —— 数据仍全部来自 store。 */

/** 左栏信息表：只列"有值"的项（没抓到的字段不占一行，避免一堆空白） */
const infoRows = computed(() => {
  const work = meta.work
  if (!work) return []
  const rows: Array<{ label: string; value: string }> = []
  const push = (label: string, value?: string) => {
    const text = value?.trim()
    if (text) rows.push({ label, value: text })
  }
  push('开发', work.maker)
  push('发行', work.maker)
  push('系列', work.series)
  push('类型', work.workType)
  push('年龄指定', work.ageRating)
  push('文件格式', work.fileFormats?.length ? work.fileFormats.join(' / ') : '')
  push('容量', work.fileSize)
  push('价格', work.price ? `${work.price} ${work.currency ?? ''}`.trim() : '')
  push('价格有效期', work.priceUntil)
  return rows
})

/** 右栏的事实条目：发售日 / 抓取时间 / 编号这类"确认性"信息 */
const rightFacts = computed(() => {
  const work = meta.work
  if (!work) return []
  const rows: Array<{ label: string; value: string }> = []
  const push = (label: string, value?: string) => {
    const text = value?.trim()
    if (text) rows.push({ label, value: text })
  }
  push('发售日', work.releaseDate)
  push('抓取时间', fetchedDateText.value)
  push('入库时间', savedDateText.value)
  push('编号', work.id)
  return rows
})

/**
 * 评分星数（0–5，**最小单位 0.5**，用户 2026-12-02 口径）：
 *   · Steam 源：商店接口只给「好评率」（如 98%），换算成 5 星制为 98 / 20 = 4.9，
 *     再**向上取整到 0.5**（= 5 星）—— 用户原话「steam评价(比如98% 提取数字 /20向上取整
 *     星级最小单位为0.5)」；
 *   · DLsite 源：自带 0–5 的分数，用户原话「DLsite最高评分为5 所以直接对原有评分数字
 *     向上取整」—— 同样向上取到 0.5 档（4.43 → 4.5）。
 * 两份数据都没有时返回 0（页面显示「暂无评分」）。
 */
const hasRating = computed(
  () =>
    // 库里的网上缓存评分（2026-12-03 新增，两个来源都有）
    Number(meta.work?.webRating ?? 0) > 0 ||
    Boolean(meta.work?.rating?.trim()) ||
    typeof steamPercent.value === 'number',
)

/** 有没有评价条数：没有时不要在星级后面挂一个「· —」 */
const hasRatingCount = computed(
  () => Number(meta.work?.webRatingCount ?? 0) > 0 || Boolean(meta.work?.ratingCount?.trim()),
)

/** Steam 好评率（百分数，0–100；没有就是 undefined） */
const steamPercent = computed(() => {
  if (meta.source !== 'steam') return undefined
  const reviews = meta.steamStats?.reviews
  const percent = reviews?.percentPositive
  return typeof percent === 'number' && Number.isFinite(percent) ? percent : undefined
})

/** 把任意分数向上取到最近的 0.5 档（4.43 → 4.5，4.0 → 4.0，0 → 0） */
function ceilToHalf(value: number): number {
  const clamped = Math.min(5, Math.max(0, value))
  return Math.min(5, Math.ceil(clamped * 2) / 2)
}

/**
 * 0–5 星评分（0.5 粒度），星级显示、排序都用它。
 *
 * 2026-12-03 改口语：库里的 `webRating`（规范化后的网上缓存评分列）优先；
 * 老记录/没入库的作品没有这一列，才回落到 raw_json 里的 rating 字符串。
 * 两条路都经过 ceilToHalf，口径不变。
 */
const ratingStars = computed(() => {
  if (meta.source === 'steam') {
    if (steamPercent.value !== undefined) return ceilToHalf(steamPercent.value / 20)
    // Steam 但还没抓到好评率：退回到库里的 webRating（入库时换算好的），再退 raw rating
    const stored = Number(meta.work?.webRating ?? 0)
    if (Number.isFinite(stored) && stored > 0) return ceilToHalf(stored)
    const raw = Number.parseFloat(meta.work?.rating ?? '')
    return Number.isFinite(raw) ? ceilToHalf(raw) : 0
  }
  const stored = Number(meta.work?.webRating ?? 0)
  if (Number.isFinite(stored) && stored > 0) return ceilToHalf(stored)
  const raw = Number.parseFloat(meta.work?.rating ?? '')
  return Number.isFinite(raw) ? ceilToHalf(raw) : 0
})

/**
 * hero 大图上的评分（2026-12-19 用户：「hero大图评分优先显示本地评分(用户评分) 没有则显示网络评分」）：
 *   · 用户评过分（meta.userRating > 0）→ 显示我的评分，文案「我的评分」；
 *   · 没评过（0）→ 回落到网络评分（ratingStars + 评价条数）。
 */
const heroRating = computed(() => (meta.userRating > 0 ? meta.userRating : ratingStars.value))
const heroRatingCountText = computed(() => {
  if (meta.userRating > 0) return '我的评分'
  return hasRatingCount.value ? ratingCountText.value : ''
})

/** 简介是否需要"展开 / 收起"：按字符数粗判（超过 220 字大概率超过 8 行） */
const summaryExpandable = computed(() => (meta.work?.summary?.length ?? 0) > 220)
/** 简介是否处于展开态（换作品时收起） */
const summaryOpen = ref(false)
watch(() => meta.work?.id, () => { summaryOpen.value = false })

/**
 * 同社团的其他作品：从游戏库列表里按 maker 匹配（同一来源内更可信，所以优先同来源）。
 * 不联网、不额外请求 —— libraryStore 在 onMounted 里已经 load 过一次。
 */
const sameMakerWorks = computed(() => {
  const current = meta.work
  const maker = current?.maker?.trim()
  if (!current || !maker) return []
  return library.works
    .filter(
      (item) =>
        item.maker?.trim() === maker &&
        !(item.workId === current.id && item.source === meta.source),
    )
    .sort((a, b) => (b.releaseDate ?? '').localeCompare(a.releaseDate ?? ''))
    .slice(0, 8)
})

/** 发售日只取年份（同社团作品那一列放不下完整日期） */
function yearOf(releaseDate?: string): string {
  const match = (releaseDate ?? '').match(/\d{4}/)
  return match ? match[0] : ''
}

/** 点「同社团作品」里的一条：换成那个作品的详情 */
function openWork(item: { workId: string; source: string }) {
  void meta.loadById(item.workId, false, item.source as typeof meta.source)
}

/** 评分与评价数：元数据里没有时显示占位符，而不是把空字符串塞进 n-statistic */
const ratingText = computed(() => meta.work?.rating?.trim() || '—')
const ratingCountText = computed(() => {
  // 优先用库里的规范化列（web_rating_count），老记录才回落到 raw_json 的字符串
  const stored = Number(meta.work?.webRatingCount ?? 0)
  if (Number.isFinite(stored) && stored > 0) return `${stored} 条`
  const count = meta.work?.ratingCount?.trim()
  return count ? `${count} 条` : '—'
})

/** 入库时间（完整日期 + 时间）与只显示日期的版本（统计卡片里用短的） */
const savedAtText = computed(() => {
  if (!meta.libraryUpdatedAt) return ''
  const time = new Date(meta.libraryUpdatedAt)
  return Number.isNaN(time.getTime()) ? '' : time.toLocaleString('zh-CN')
})
const savedDateText = computed(() => {
  if (!meta.libraryUpdatedAt) return ''
  const time = new Date(meta.libraryUpdatedAt)
  return Number.isNaN(time.getTime()) ? '' : time.toLocaleDateString('zh-CN')
})

/** 元数据抓取时间（raw_json 里的 fetchedAt；「游戏统计」页用） */
const fetchedDateText = computed(() => {
  const fetchedAt = meta.work?.fetchedAt
  if (!fetchedAt) return ''
  const time = new Date(fetchedAt)
  return Number.isNaN(time.getTime()) ? '' : time.toLocaleDateString('zh-CN')
})

/** 上次启动时间：日期 + 时分（从动作栏搬到左窄栏「库与游玩」） */
const lastLaunchText = computed(() => {
  if (!meta.lastLaunchAt) return ''
  const time = new Date(meta.lastLaunchAt)
  if (Number.isNaN(time.getTime())) return ''
  return time.toLocaleString('zh-CN', {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
})

/**
 * 运行总时长：不足 1 小时显示分钟，超过 1 小时显示一位小数的小时（从动作栏搬到左窄栏）。
 * 后端每 5 秒轮询会带上"含当前会话"的实时总时长，所以运行中这个数字会自己涨。
 */
const playTimeText = computed(() => {
  const seconds = meta.playTimeTotalSeconds
  if (!Number.isFinite(seconds) || seconds <= 0) return ''
  const minutes = Math.floor(seconds / 60)
  if (minutes < 1) return '不到 1 分钟'
  if (minutes < 60) return `${minutes} 分钟`
  const hours = seconds / 3600
  return `${hours >= 10 ? Math.round(hours) : Math.round(hours * 10) / 10} 小时`
})

/** 左窄栏「库与游玩」：原动作栏的状态组（库状态 / 入库时间 / 启动方式 / 上次启动 / 运行总时长） */
const statusRows = computed(() => {
  const rows: Array<{ label: string; value: string }> = []
  rows.push({ label: '库状态', value: meta.stored ? '已入库' : '未入库' })
  if (!meta.stored) return rows
  if (savedDateText.value) rows.push({ label: '入库时间', value: savedDateText.value })
  rows.push({ label: '启动方式', value: meta.effectiveLaunchMode === 'steam' ? '通过 Steam' : '本地程序' })
  rows.push({ label: '上次启动', value: lastLaunchText.value || '尚未启动' })
  rows.push({ label: '运行总时长', value: playTimeText.value || '—' })
  return rows
})

/**
 * 收藏占位按钮（2026-12-19 用户「收藏功能未来会加 留下 api 空接口 未来实现」）：
 * 后端 LibraryService.GetFavorite / SetFavorite 空方法 + bindings 已留；点击先 toast 提示。
 */
function handleFavoritePlaceholder() {
  toastWarning('收藏功能开发中', { description: '收藏接口已预留，后续版本开放' })
}

/**
 * 短评（2026-12-02 用户要求「下短评」）：存在 raw_json 的 review 键里，
 * 由「编辑」页的短评输入框写入（走 UpdateMeta 打补丁，重新抓取不会覆盖）。
 * 它不是商店评价，是用户自己写的一句话观感 —— 所以文案上刻意与「评价数」区分开。
 */
const reviewText = computed(() => {
  const value = meta.work?.review
  return typeof value === 'string' ? value.trim() : ''
})

/** Steam 评价汇总（只有 Steam 源才有）：好评如潮 97%（218,393 篇）
 *  （2026-12-03 起只用在「作品信息」页标题行的评分行；原「游戏统计」tab 里那一份已移走） */
const steamReviewText = computed(() => {
  const reviews = meta.steamStats?.reviews
  if (!reviews || !reviews.count) return ''
  return `${reviews.label?.trim() || '评价'} ${reviews.percentPositive}%`
})

/**
 * 重新抓取元数据：跳过本地库缓存，强制联网再解析一次。
 *
 * 2026-12-13 用户要求「刷新成功土司提醒去除」：成功后不再弹「刷新完成」。
 * 这次抓取的结果本身就会把整页内容刷一遍，看得见的更新比一条 toast 更能说明"成功了"；
 * 失败仍由 store（metaStore.fail）弹错误提示，所以出问题时不会被吞掉。
 */
async function refetch() {
  const work = meta.work
  if (!work || meta.loading) return
  await meta.loadById(work.id, true)
}

/**
 * 游戏运行状态轮询：每 5 秒问一次，游戏启动/退出后按钮能在几秒内从
 * 「游戏启动」切成「运行中」再切回来；窗口重新获得焦点时立刻刷新一次。
 *
 * 2026-12-13 起轮询本身抽到 composables/useGameStatusPolling.ts —— 因为同一个需求
 * 在 library 页的 hero 轮播上也有一份，两处各写一套只会让"某一边忘了刷新"这种 bug
 * 再来一次。这里只保留"查什么"（metaStore.refreshGameStatus），"什么时候查"交给它。
 *
 * enabled 用 meta.stored：没入库的作品后端没有可查的记录，轮询只会得到一堆空结果。
 */
const statusPolling = useGameStatusPolling(() => meta.refreshGameStatus(), {
  enabled: () => meta.stored,
})

/**
 * 「游戏启动」按钮的处理：先等 store 里的启动动作跑完，再排上启动后的几次状态复核。
 *
 * 为什么不能直接绑 meta.launchGame（2026-12-13）：那个函数内部只在成功/失败时各
 * refreshGameStatus 一次，进程真正跑起来（尤其 Steam 方式要等客户端拉起）往往比
 * 那一次查询晚 —— 中间这段空窗按钮会停在「启动中」的旧判断上。
 * 与 hero 用同一套 recheckAfterLaunch（800ms / 2.5s / 5s），两处体验才一致。
 */
async function handleLaunch() {
  await meta.launchGame()
  statusPolling.recheckAfterLaunch()
}

/**
 * 「入库」按钮 —— 这是**唯一**会把作品收进游戏库的动作：
 *   后端 `Store` 抓文本元数据写进库、把封面（优先 webp）落到 covers/ 并记账；
 *   搜索和打开详情都只读不写，所以游戏库里只会出现点过入库的作品。
 * 入库成功后重拉一次游戏库列表，卡片（含封面）立刻可见 —— 否则库里还停在"没有这件作品"。
 */
async function handleStoreIn() {
  if (meta.stored) return
  await meta.storeIn()
  // 成功/失败提示由 store 统一弹 toast（见 stores/metaStore.ts 的 done/fail）
  if (meta.stored) await library.load(true)
}

/** 滚动容器引用（切换作品时回到顶部，避免停在上一个作品滚下去的位置） */
const scrollEl = ref<HTMLElement | null>(null)

watch(
  () => meta.work?.id,
  () => {
    workPalette.value = null
    if (scrollEl.value) scrollEl.value.scrollTop = 0
  },
)

onMounted(() => {
  // 列表本身不在这页渲染；这里只是让游戏库 store 有数据（hero 的竖版封面、入库后新卡片都要它）
  void library.load()
  // 从别的页面进来时 store 里可能已经有作品（applyWork 已检测过），这里再对齐一次。
  // 轮询的首次查询由 useGameStatusPolling 的 onMounted 负责，这里只补这一次"立刻对齐"。
  void meta.refreshGameStatus()
})
</script>

<style scoped>
/* ===== 页面底色：Hikarinagi 式动态配色（2026-12-19 用户：「work去除玻璃反色 改用hikarinagi的动态配色」）=====
   去掉玻璃效果（不再渲染 .work-page-ambient 模糊底、不再有半透明卡片）；
   底色 / 卡片 / 边框由 hero 图取出的动态主色与当前主题色混出（见 dynamicStyle）。 */
.works-page {
  position: relative;
  isolation: isolate;
  background: var(--work-dyn-bg, var(--color-bg-primary));
}

/* ===== 整页滚动容器 =====
   2026-12-19 改版：由「固定高度内部滚」改成整页滚动（overflow-y-auto），
   滚动条隐藏（scrollbar-width:none）与旧口径一致；同时作为容器查询的宿主，
   下方断点按内容区真实宽度判断（DPR 1.25 / 侧栏开合都不会算错）。 */
.work-scroll {
  position: relative;
  scrollbar-width: none;
  container-type: inline-size;
  container-name: workpage;
}

.work-scroll::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
  height: 0 !important;
}

/* ===== hero + 动作栏（动作栏在 hero 的 #actions 插槽里）===== */
.work-glass {
  position: relative;
  flex-shrink: 0;
}

/* hero 里动作栏改透明铺开（不再是一张实色卡片） */
.work-glass :deep(.work-topbar) {
  background: transparent;
  border: 0;
  padding: 0;
}

.work-glass :deep(.work-topbar--glass) {
  background: transparent;
}

/* hero 动作栏（MetaWorkTopBar 打在 #actions 插槽里，样式归 WorksPage 作用域）：
   透明铺开压在 hero 图上；右侧图标按钮与文字按钮改成压在图片上的白色口径 */
.work-hero :deep(.work-topbar) {
  background: transparent;
  border: 0;
  padding: 0;
  gap: 12px;
  flex-wrap: wrap;
}

.work-hero :deep(.work-topbar .work-topbar-icon) {
  width: 34px;
  height: 34px;
  border-radius: 999px;
  background: color-mix(in srgb, #000 34%, transparent);
  border: 1px solid color-mix(in srgb, #fff 24%, transparent);
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
}

.work-hero :deep(.work-topbar .n-button) {
  --n-text-color: #fff !important;
  --n-text-color-hover: #fff !important;
  --n-text-color-pressed: #fff !important;
  --n-text-color-focus: #fff !important;
}

/* 收藏占位按钮：压在 hero 图上 → 半透明浅底白字（与主按钮区分） */
.work-fav-btn {
  --n-color: color-mix(in srgb, #000 34%, transparent) !important;
  --n-color-hover: color-mix(in srgb, #000 46%, transparent) !important;
  --n-color-pressed: color-mix(in srgb, #000 52%, transparent) !important;
  --n-color-focus: color-mix(in srgb, #000 46%, transparent) !important;
  --n-border: 1px solid color-mix(in srgb, #fff 26%, transparent) !important;
  --n-border-hover: 1px solid color-mix(in srgb, #fff 44%, transparent) !important;
  --n-text-color: #fff !important;
  --n-text-color-hover: #fff !important;
  --n-text-color-pressed: #fff !important;
  --n-text-color-focus: #fff !important;
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
}

/* ===== 吸顶子导航（参考页的 sticky subnav）=====
   迷你封面 + 标题/评分 + 下划线 tab 条（作品信息/游戏统计/编辑）+ 右侧游玩状态胶囊。 */
.work-subnav {
  position: sticky;
  top: 0;
  z-index: 20;
  background: var(--work-dyn-bg, var(--color-bg-primary));
  border-bottom: 1px solid var(--work-dyn-border, var(--color-border-light));
}

/* 2026-12-19 用户「hero与tab柔和过渡 同色调」：
   子导航（tab 条）顶部向上铺一段同色渐变，把 hero 底部（同用 --work-dyn-bg 收尾）
   与 tab 条之间的边界柔化掉；吸顶后这段会在滚动容器顶部被裁掉，不影响吸顶观感。 */
.work-subnav::before {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  top: -36px;
  height: 36px;
  pointer-events: none;
  background: linear-gradient(to bottom, transparent, var(--work-dyn-bg, var(--color-bg-primary)));
}

.work-subnav-inner {
  display: flex;
  align-items: center;
  gap: 14px;
  height: 58px;
  padding: 0 28px;
  min-width: 0;
}

.work-subnav-tabs {
  display: flex;
  align-items: stretch;
  align-self: stretch;
  gap: 24px;
  min-width: 0;
  margin-left: 0;
}

.work-tab-btn {
  display: inline-flex;
  align-items: center;
  height: 100%;
  padding: 0 2px;
  border: 0;
  border-bottom: 2px solid transparent;
  background: transparent;
  font: inherit;
  font-size: 14px;
  font-weight: 400;
  line-height: 1.4;
  white-space: nowrap;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition:
    color var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter);
}

.work-tab-btn:hover {
  color: var(--color-text-secondary);
}

.work-tab-btn--on {
  font-weight: 500;
  color: var(--color-text-primary);
  border-bottom-color: var(--color-primary);
}

.work-tab-btn:focus-visible {
  outline: 2px solid var(--color-ring);
  outline-offset: -3px;
  border-radius: 4px;
}

/* ===== 下方两栏：左窄栏（全部信息/制作信息，sticky）+ 右主栏（tab 内容） ===== */
.work-tabs-wrap {
  position: relative;
  isolation: isolate;
  flex: 0 0 auto;
  display: flex;
  flex-direction: column;
}

.work-below {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 24px;
  align-items: start;
  width: 100%;
  max-width: 1480px;
  margin: 0 auto;
  padding: 24px 28px 56px;
  box-sizing: border-box;
}

/* 只有「作品信息」tab 才显示左侧信息栏（2026-12-19 用户：左侧作品信息栏只保留在作品信息 tab 内） */
.work-below--info {
  grid-template-columns: 300px minmax(0, 1fr);
}

/* 左窄栏：sticky 跟随滚动；内容超长时内部自己滚（滚动条隐藏） */
.work-side {
  position: sticky;
  top: calc(58px + 16px);
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
  max-height: calc(100vh - 58px - 32px);
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
  padding-right: 2px;
}

.work-side::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
}

/* 左栏卡片（参考页左栏是直接排在背景上的信息块；这里用 16px 圆角卡片承载，贴合全站卡片口径） */
.work-side-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
  padding: 16px 18px;
  border: 1px solid var(--work-dyn-border, var(--color-border-light));
  border-radius: 16px;
  background: var(--work-dyn-card, var(--color-bg-card));
}

.work-side-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.work-side-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--color-text-primary);
}

.work-side-head .work-side-title {
  margin: 0;
}

.work-side-card .work-info-table--facts {
  padding-top: 10px;
  border-top: 1px solid var(--color-border-light);
}

.work-side-card .work-info-foot {
  padding-top: 10px;
  border-top: 1px solid var(--color-border-light);
}

/* 信息表：label 定宽灰字 + 值可换行 */
.work-info-table {
  display: grid;
  grid-template-columns: 64px minmax(0, 1fr);
  gap: 6px 10px;
  margin: 0;
}

.work-info-table dt {
  font-size: 11px;
  line-height: 1.6;
  color: var(--color-text-tertiary);
}

.work-info-table dd {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.work-info-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.work-info-open-btn {
  width: 100%;
}

.work-info-open-label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

/* 同社团作品：一行一个「名字 + 年份」 */
.work-info-same {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.work-info-same-link {
  display: flex !important;
  width: 100%;
  justify-content: space-between;
  gap: 8px;
  text-align: left;
}

.work-info-same-year {
  flex-shrink: 0;
  font-size: 11px;
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

/* ===== 右主栏：tab 内容卡片 ===== */
.work-main {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.work-panel {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}

.work-card {
  min-width: 0;
  padding: 20px 22px;
  border: 1px solid var(--work-dyn-border, var(--color-border-light));
  border-radius: 16px;
  background: var(--work-dyn-card, var(--color-bg-card));
}

.work-info-section {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.work-info-section-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  min-height: 24px;
}

.work-info-heading {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--color-text-primary);
}

.work-info-count {
  margin-left: 4px;
  font-size: 12px;
  font-weight: 400;
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.work-info-text {
  margin: 0;
  font-size: 14px;
  line-height: 1.8;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.work-info-text--clamped {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 8;
  line-clamp: 8;
  overflow: hidden;
}

.work-info-ratings {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  margin-left: auto;
}

.work-info-rating-group {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.work-info-rating-label {
  font-size: 11px;
  line-height: 1.4;
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.work-info-rating-group--mine .work-info-rating-label {
  color: var(--color-text-secondary);
  font-weight: 500;
}

.work-info-ratings-sep {
  width: 1px;
  height: 14px;
  background: var(--color-border-light);
  flex-shrink: 0;
}

.work-info-rating-text {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
}

.work-info-rating-text--empty {
  font-weight: 400;
  color: var(--color-text-tertiary);
}

.work-review-text {
  margin: 0;
  font-size: 14px;
  line-height: 1.8;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

/* 「游戏统计」「编辑」里的 naive 卡片也套动态配色与 16px 圆角 */
.works-page :deep(.n-card) {
  border-radius: 16px;
  background-color: var(--work-dyn-card, var(--color-bg-card)) !important;
  border-color: var(--work-dyn-border, var(--color-border-light)) !important;
}

/* ===== 容器查询（按内容区真实宽度，而不是视口宽度） ===== */
@container workpage (max-width: 900px) {
  .work-subnav-inner {
    gap: 14px;
    padding: 0 16px;
  }

  .work-subnav-tabs {
    gap: 16px;
  }

  .work-below {
    grid-template-columns: 1fr;
    gap: 16px;
    padding: 16px 16px 40px;
  }

  .work-below--info {
    grid-template-columns: 1fr;
  }

  .work-side {
    position: static;
    max-height: none;
    overflow: visible;
  }
}

@container workpage (max-width: 640px) {
  .work-subnav-tabs {
    margin-left: 0;
  }

  .work-card {
    padding: 16px;
  }

  .work-info-ratings {
    margin-left: 0;
  }
}
</style>
