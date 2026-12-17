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
  <!-- 全站唯一一张模糊遮罩（用户 2026-11-25：「只使用一张模糊遮罩 … 不使用多张遮罩」）：
       --work-hero-image = 后端预模糊好的那张图，只铺在 .work-page-ambient 这一层；
       各内容容器用半透明底透出它（2026-11-25 用户要求取消视差，遮罩保持静态）。
       2026-11-28 用户：「浅色模式默认不使用 blur hero 模糊遮罩，设置里面可以调整，
       选择在什么模式下使用玻璃效果，通过勾选决定」——所以这一层由
       appStore.glassEnabled(当前明暗) 控制，关掉时整层不渲染、卡片也恢复实色底。 -->
  <!-- 2026-12-02 用户：「work界面全屏显示 不在外套容器」——
       去掉 max-w-6xl 居中：hero / 动作栏 / tab 区一直铺到内容区左右两边。
       MainLayout 的 p-6 仍是外层留白，页面内部不再套第二层容器。 -->
  <div ref="pageEl" class="works-page w-full h-full min-h-0 flex flex-col" :class="{ 'works-page--glass': glassOn }" :style="glassStyle">
    <div
      v-if="glassOn && meta.heroBlurred"
      class="work-page-ambient"
      aria-hidden="true"
    />
    <!-- 自己开滚动（MainLayout 的 router-view 是 overflow-hidden）；上下边缘按滚动位置渐隐。
         overflow-x-hidden：遮罩层用负 inset / scale 外扩，曾把容器撑出 27px 横向溢出。

         2026-12-02 用户「work界面全屏显示 不在外套容器」：
         · 原来那两层嵌套 n-split（左留白 / 内容 / 右留白）已整块移除；
         · 路由带 meta.fullBleed，MainLayout 不再给这页加 p-6，所以这里也**不加左右内边距**
           （原来有 pr-2），hero / 动作栏 / tab 区直接贴到内容区两边。

         2026-12-02 用户「右边卡片高度与软件卡片窗口高度相同」：
         整页改成**不再整体滚动**的固定布局 —— 根容器 h-full + overflow-hidden，
         hero 与动作栏按内容自然高度，tab 区用 flex-1 吃掉剩下的全部高度，
         tab 面板里的两栏卡片随之撑满（右边卡片 = 窗口高 − hero − 动作栏 − tab 条），
         内容超出时由 tab 面板内部自己滚，而不是整页滚。
         所以这里不再挂 v-scroll-fade / overflow-y-auto（那些是整页滚时代的产物）。 -->
    <div
      ref="scrollEl"
      class="work-scroll h-full min-h-0 overflow-hidden flex flex-col gap-0 select-text"
    >
              <template v-if="meta.work">
                <!-- hero 与动作栏包在一层「模糊 hero 遮罩」里（2026-11-25 用户口径：
                     hero 画面本身不模糊；用**后端预模糊好的一张图**给所有 UI 做遮罩，
                     不做玻璃反光效果，也不在 CSS 里做 filter: blur）。
                     · --work-hero-image = 那张预模糊图的 data URL（所有遮罩层共用同一张 bitmap）；
                     · 动作栏内部盖一层同图遮罩（向右淡出），见 MetaWorkTopBar 的 ::after。 -->
                <div class="work-glass">

                  <!-- 顶部大图：背景图（后端缓存的本地图）+ 作品名 + 标签 + 竖版封面 -->
                  <MetaWorkHero
                    :work="meta.work"
                    :background-src="meta.heroSrc"
                    :cover-src="coverSrc"
                    :tags="meta.tagList"
                    :source-label="sourceLabel"
                    :source="meta.source"
                    :stored="meta.stored"
                    :play-status="meta.playStatus"
                    :play-status-saving="meta.playStatusSaving"
                    @set-play-status="meta.setPlayStatus"
                    @back="goLibrary"
                    @hero-context-menu="openHeroMenu"
                  />

                  <!-- 动作栏：仿截图一（左动作 / 中状态 / 右图标） -->
                  <MetaWorkTopBar
                    :glass="glassOn"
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
                    :library-updated-at="meta.libraryUpdatedAt"
                    :last-launch-at="meta.lastLaunchAt"
                    :play-time-total-seconds="meta.playTimeTotalSeconds"
                    @download="handleStoreIn"
                    @launch="handleLaunch"
                    @change-path="meta.changeGamePath"
                    @set-launch-mode="meta.setGameLaunchMode"
                    @refetch="refetch"
                    @open-folder="handleOpenGameFolder"
                  />
                </div>

                <!-- exe 被删除/移走、入库/启动失败、启动成功等一次性反馈统一走 toast
                     （2026-11-25 用户要求：页面内的 MetaMessage 全部改成 toast） -->

                <!-- tab 区（下划线 tab + 选中后的内容卡片）也做同一套模糊 hero 遮罩：
                     环境层垫在整块 tab 区后面，tab 内的内容卡片半透明 + 背景模糊，
                     模糊 hero 会从卡片底下透上来（用户 2026-11-25：「tab 显示界面也做遮罩」）。 -->
                <div class="work-tabs-wrap">
                  <n-tabs v-model:value="activeTab" type="line" class="work-tabs">
                  <!-- ① 作品信息（2026-12-02 用户给了一张 VNDB 作品页截图作为参考：
                       「排版可以参考这张」）。按那张图的三栏结构落地：
                         左窄栏 = 信息表（开发 / 发行 / 类型 / 价格 / 格式 / 容量…）
                                 + 标签 + 同社团作品 + 编号/入库时间脚注；
                         中主栏 = 简介（可展开 / 收起）+ 作品信息表 + 短评；
                         右窄栏 = 评分星级与评价数 + 发售/入库等事实 + 原始页面入口；
                       短评 = 用户自己写的评价，存 raw_json 的 review 键。
                       三栏各自是一张**实色卡片**（2026-12-02 用户：「作品信息界面不使用全透明背景卡片」）。 -->
                  <n-tab-pane name="info" tab="作品信息">
                    <div class="work-info-host">
                    <div class="work-info-layout">
                      <!-- ===== 左：信息表 ===== -->
                      <aside class="work-info-aside">
                        <dl class="work-info-table">
                          <template v-for="row in infoRows" :key="row.label">
                            <dt>{{ row.label }}</dt>
                            <dd>{{ row.value }}</dd>
                          </template>
                        </dl>

                        <div class="work-info-block">
                          <div class="work-info-block-head">
                            <span>标签</span>
                            <n-button
                              v-if="meta.stored"
                              text
                              size="tiny"
                              title="在「编辑」里增删标签"
                              @click="activeTab = 'edit'"
                            >
                              <template #icon>
                                <span class="i-lucide-plus icon-xs" aria-hidden="true" />
                              </template>
                            </n-button>
                          </div>
                          <MetaTags v-if="meta.tagList.length" :tags="meta.tagList" :limit="app.tagLimit" />
                          <p v-else class="m-0 text-[11px] text-tertiary">还没有标签</p>
                        </div>

                        <div v-if="sameMakerWorks.length" class="work-info-block">
                          <div class="work-info-block-head">
                            <span>同社团作品</span>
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
                        </div>

                        <div class="work-info-foot">
                          <code class="font-mono">{{ meta.work.id }}</code>
                          <span v-if="savedAtText">入库时间：{{ savedAtText }}</span>
                          <n-tag v-if="meta.cached" size="small" :bordered="true">本地缓存</n-tag>
                        </div>

                        <!-- 原右栏（第三张卡片）在 2026-12-02 被去掉，它里面的
                             「发售日 / 抓取时间 / 编号」与原始页面入口并到这里，
                             信息不丢、只是不再单独占一张卡。 -->
                        <dl v-if="rightFacts.length" class="work-info-table work-info-table--facts">
                          <template v-for="row in rightFacts" :key="row.label">
                            <dt>{{ row.label }}</dt>
                            <dd>{{ row.value }}</dd>
                          </template>
                        </dl>

                        <n-button
                          v-if="meta.work.sourceUrl"
                          size="small"
                          tag="a"
                          :href="meta.work.sourceUrl"
                          target="_blank"
                          rel="noreferrer noopener"
                          class="work-info-open-btn"
                        >
                          <template #icon>
                            <span class="i-lucide-external-link icon-xs" aria-hidden="true" />
                          </template>
                          <!-- 用户第 8 条：来源名紧挨来源图标（图标放在「打开」与来源名之间，
                               外链图标仍在按钮最左，两者不冲突） -->
                          <span class="work-info-open-label">
                            <span>打开</span>
                            <SourceIcon :source="meta.source" :size="14" />
                            <span>{{ sourceLabel }}作品页</span>
                          </span>
                        </n-button>
                      </aside>

                      <!-- ===== 中：简介 + Outline + 短评 ===== -->
                      <div class="work-info-main">
                        <section class="work-info-section">
                          <!-- 标题行 = 「简介」+ 右侧评分（2026-12-02 用户：
                               「评分被压缩到底部 改为评分在右侧上方 即简介上方」）。
                               评分从右栏挪到这一行的右端：它属于"这一页的第一印象"，
                               跟着简介标题走，就不会在窄窗口被挤到最底下。
                               星级 + 分数 + 评价数 + Steam 好评，四个信息挤在一行，
                               窄的时候自动换行（flex-wrap）。 -->
                          <div class="work-info-section-head">
                            <h2 class="work-info-heading">简介</h2>
                            <!-- 评分区（2026-12-03 用户要求）：
                                 「在作品信息的原本的评价（网上爬取的评价）左侧添加用户自定义的可选评价，
                                   用原先的星级显示组件 但是可选；数据库的评价字段分为两份 ——
                                   一份网上缓存评价，一份用户评价（初始为 0 代表没有评价）」。
                                 所以这里并排两颗星：
                                   左 = 我的评价（可点，0 = 没评，再点同一档取消）
                                   右 = 网上评分（只读，原来的星级组件） -->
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

                        <section v-if="meta.work.outline?.length" class="work-info-section">
                          <div class="work-info-section-head">
                            <h2 class="work-info-heading">作品信息表 <span class="work-info-count">{{ meta.work.outline.length }}</span></h2>
                          </div>
                          <MetaKeyValueList :rows="meta.work.outline" plain />
                        </section>

                        <section class="work-info-section">
                          <div class="work-info-section-head">
                            <h2 class="work-info-heading">短评 <span class="work-info-count">{{ reviewText ? reviewText.length : 0 }}</span></h2>
                            <n-button
                              v-if="meta.stored"
                              text
                              size="tiny"
                              type="primary"
                              @click="activeTab = 'edit'"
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

                        <!-- VNDB 附加信息（发行 / 角色 / 制作人员 / 关联作品） -->
                        <MetaVndbDetails
                          v-if="meta.source === 'vndb' && meta.work.vndb"
                          :vn="meta.work.vndb"
                          :releases="meta.work.vndbReleases"
                          :characters="meta.work.vndbCharacters"
                          @open="openVndbRelation"
                        />
                      </div>
                    </div>
                    </div>
                  </n-tab-pane>

                  <!-- ② 游戏统计：2026-12-03 用户「游戏统计界面全部内容替换为 游戏运行分析
                       使用统计数据界面相关表格 复用逻辑 但 work 界面表只显示当前游戏在表上数据
                       并显示启动天数 启动次数 最长启动时间」。
                       原来那张「评分 / 发售日 / 容量 / 入库时间 / 抓取时间 + 两个外链」卡片与
                       MetaSteamStats 整块移出（用户选了「全部移走，这一页只放游戏运行分析」）——
                       那些字段在「作品信息」页都有一份，不必在统计页再摆一次。
                       tab 名称按用户选择保持「游戏统计」不变。 -->
                  <n-tab-pane name="stats" tab="游戏统计">
                    <MetaWorkPlayStats :work-id="meta.work.id" :source="meta.source" />
                  </n-tab-pane>

                  <!-- ③ 编辑：元数据表单 + 标签（都先改草稿，点各自的「保存」才写库） -->
                  <n-tab-pane name="edit" tab="编辑">
                    <div class="work-pane-scroll flex flex-col gap-2">
                      <div class="card-stack">
                        <n-card size="small">
                          <MetaWorkEditorForm />
                        </n-card>

                        <n-card size="small">
                          <MetaTagEditor />
                        </n-card>
                      </div>

                      <p class="m-0 text-xs text-tertiary">
                        元数据与标签都是「改完点保存」才写库：元数据走打补丁（只提交改过的字段），
                        标签整份覆盖；清空某项输入框保存后，raw_json 与库里对应的列会一起清掉。
                        想重新抓取原站数据用动作栏右侧的刷新图标（抓取只读，不会覆盖这里的修改）。
                      </p>
                    </div>
                  </n-tab-pane>
                </n-tabs>
                </div>
              </template>

              <!-- 正在读取作品（缓存/网络都可能有一次 IPC）：用骨架屏占位
                   （用户 2026-11-27：数据加载中可以调用 naive 的 Skeleton），
                   别先渲染一帧「还没有选中作品」的空状态 —— 那就是打开作品页时闪的那一下。 -->
              <div v-else-if="meta.loading" class="flex flex-col gap-2" aria-busy="true">
                <n-skeleton height="340px" :sharp="true" />
                <n-skeleton height="56px" :sharp="true" />
                <n-skeleton height="220px" :sharp="true" />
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
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  NButton,
  NCard,
  NDropdown,
  NSkeleton,
  NTabPane,
  NTabs,
  NTag,
} from 'naive-ui'
import { useMetaStore } from '../stores/metaStore'
import { gameApi } from '../services/gameService'
import { libraryApi } from '../services/libraryService'
import { sourceLabelOf } from '../services/sources'
import { toastError, toastSuccess, toastWarning } from '../utils/toast'
import { richOption, renderRichDropdownRow } from '../utils/dropdownMenu'
import { useLibraryStore } from '../stores/libraryStore'
import { useAppStore } from '../stores/App'
import { useThemeStore } from '../stores/Theme'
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
import SourceIcon from '../components/ui/SourceIcon.vue'

// 状态与请求全在 store 里；本页面只做排布。
const router = useRouter()
const meta = useMetaStore()
const library = useLibraryStore()
const app = useAppStore()
const theme = useThemeStore()

/**
 * 当前明暗模式下是否启用「玻璃效果」（模糊 hero 遮罩 + 半透明卡片）。
 * 用户 2026-11-28：浅色默认关、深色默认开，两个开关都在设置页勾选
 * （见 stores/App.ts 的 glassLight / glassDark）。
 */
const glassOn = computed(() => app.glassEnabled(theme.isDark ? 'dark' : 'light'))

/**
 * 当前选中的 tab（仿截图二的下划线切换）。
 * 默认落在「作品信息」而不是「游戏统计」：从游戏库点封面进来时，第一眼想看的是简介与元数据。
 */
const activeTab = ref('info')

/* 2026-12-02 用户「work界面全屏显示 不在外套容器」：
   原来这一整块是「左右两侧 1px 面板分割」的宽度计算（外层切左留白、内层切右留白）。
   嵌套 n-split 已从模板移除，所以这一块连同 measureSplits / watchSplitHost 一起删掉；
   app store 的 worksSplitLeft / worksSplitRight 保留（旧值只是不再参与布局）。 */

/** 预模糊 hero 图作为 CSS 变量传给唯一那张遮罩：不再做任何 filter: blur */
const glassStyle = computed<Record<string, string>>(() => {
  const style: Record<string, string> = {}
  const url = meta.heroBlurred
  if (url) style['--work-hero-image'] = `url("${url}")`
  return style
})

/** 来源名称：hero 的小字与「打开 xxx 作品页」按钮都用它 */
const sourceLabel = computed(() => sourceLabelOf(meta.source))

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
}

const heroImageOpen = ref(false)
const heroPickPath = ref('')
const heroImageSaving = ref(false)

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

watch(
  () => meta.work?.id,
  () => {
    closeHeroMenu()
    heroImageOpen.value = false
    heroPickPath.value = ''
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
 * hero 右侧的竖版小图：**优先用游戏库卡片那张本地封面**（用户要求），
 * 作品还没入库 / 库里没封面时才退回抓来的远程封面 URL。
 */
const coverSrc = computed(() => {
  const work = meta.work
  if (!work) return ''
  return library.coverFor({ source: meta.source, workId: work.id }) || work.coverUrl || ''
})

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

/** 页面根与滚动容器：遮罩盒子测量 / 滚动容器引用（2026-11-25 起遮罩静态，无视差） */
const pageEl = ref<HTMLElement | null>(null)
const scrollEl = ref<HTMLElement | null>(null)
let scrollFrame = 0

/**
 * 用户 2026-11-25：「遮罩随滚轮平移，滚轮向下多少、模糊图片向上多少，向下多少、向上多少（绝对位置不变）」。
 * 也就是 1:1 跟随内容：只把 transform 设成 -scrollTop，绝对位置（top/left/height 变量）完全不动，
 * 不做任何倍率视差；rAF 合并滚动事件，只写一个合成层 transform。
 */
function applyMaskScroll() {
  const mask = pageEl.value?.querySelector<HTMLElement>('.work-page-ambient')
  if (!mask) return
  const top = scrollEl.value?.scrollTop ?? 0
  mask.style.transform = `translate3d(0, ${-top}px, 0)`
}

function handleScroll() {
  if (scrollFrame !== 0) return
  scrollFrame = requestAnimationFrame(() => {
    scrollFrame = 0
    applyMaskScroll()
  })
}

/**
 * 用户 2026-11-25：「遮罩范围只在 hero 图下方」「和 hero 图大小一致」。
 * 把唯一遮罩量成 hero 的正下方、同宽同高的矩形（配合后端上下镜像 = 一张倒影）。
 * 用 ResizeObserver 跟 hero 尺寸（标题换行、标签行数、窗口缩放都会变）。
 */
let maskObserver: ResizeObserver | null = null
function measureMaskBox() {
  const root = pageEl.value
  const scroll = scrollEl.value
  const hero = root?.querySelector<HTMLElement>('.work-hero')
  if (!root || !scroll || !hero) return
  const rootRect = root.getBoundingClientRect()
  const scrollRect = scroll.getBoundingClientRect()
  const heroRect = hero.getBoundingClientRect()
  // hero 在滚动内容里的下沿（换算回未滚动坐标，遮罩不会跟着滚走）
  const heroBottomInScroll = heroRect.bottom - scrollRect.top + scroll.scrollTop
  root.style.setProperty('--mask-top', `${scrollRect.top - rootRect.top + heroBottomInScroll}px`)
  root.style.setProperty('--mask-left', `${Math.max(0, heroRect.left - rootRect.left)}px`)
  root.style.setProperty('--mask-right', `${Math.max(0, rootRect.right - heroRect.right)}px`)
  root.style.setProperty('--mask-height', `${heroRect.height}px`)
  applyMaskScroll()
}

function watchMaskBox() {
  measureMaskBox()
  const hero = pageEl.value?.querySelector<HTMLElement>('.work-hero')
  if (!maskObserver) maskObserver = new ResizeObserver(() => measureMaskBox())
  maskObserver.disconnect()
  if (hero) maskObserver.observe(hero)
  if (pageEl.value) maskObserver.observe(pageEl.value)
}

watch(
  () => meta.work?.id,
  () => void nextTick(() => {
    watchMaskBox()
  }),
)

onMounted(() => {
  // 列表本身不在这页渲染；这里只是让游戏库 store 有数据（hero 的竖版封面、入库后新卡片都要它）
  void library.load()
  // 从别的页面进来时 store 里可能已经有作品（applyWork 已检测过），这里再对齐一次。
  // 轮询的首次查询由 useGameStatusPolling 的 onMounted 负责，这里只补这一次"立刻对齐"。
  void meta.refreshGameStatus()
  window.addEventListener('resize', measureMaskBox)
  void nextTick(() => {
    watchMaskBox()
  })
})

onUnmounted(() => {
  window.removeEventListener('resize', measureMaskBox)
  maskObserver?.disconnect()
  maskObserver = null
  if (scrollFrame !== 0) cancelAnimationFrame(scrollFrame)
  scrollFrame = 0
})
</script>

<style scoped>
/* ===== 页面背景遮罩（2026-11-25 用户要求「背景也做遮罩」）=====
   同一张 hero 图的模糊拷贝铺满页面背景，径向 mask 只留在上方与两侧、往下淡出：
   blur 半径压到 22px —— 大半径 filter 在滚动时每帧重算，是上下滑卡顿的主因之一；
   tab 内容区保持干净，但空白处（卡片间隙、页面留白）能看到作品的氛围色。
   负 z-index + 根节点 isolation：垫在页面背景之上、所有内容之下。 */
.works-page {
  position: relative;
  isolation: isolate;
}

/* 用户第 7 条：大部分卡片改 10px 圆角，但 work 界面卡片保持方角。
   全局 Card.borderRadius 在 naiveTheme 里已改为 10px，这里只在 works 页内部覆盖回 0；
   :deep 穿透到 MetaSection / MetaWorkPlayStats / 编辑表单等子组件里的 n-card，
   不影响其它页面。 */
.works-page :deep(.n-card) {
  border-radius: 0 !important;
}

.work-page-ambient {
  position: absolute;
  /* 只在 hero 下方、和 hero 图同宽同高（2026-11-25 用户要求）：
     top/left/right/height 由 script 量出，配合上下镜像就是一张「倒影」。 */
  top: var(--mask-top, 0px);
  left: var(--mask-left, 0px);
  right: var(--mask-right, 0px);
  height: var(--mask-height, 340px);
  will-change: transform;
  /* 遮罩在内容下方（用户 2026-11-25：只对卡片做半透明，UI 不做半透明）。
     卡片用 75% 底让它透出来；动作栏 / tab 条 / 按钮保持不透明，不盖遮罩。 */
  z-index: -1;
  background-image: var(--work-hero-image, none);
  background-position: center 18%;
  background-size: cover;
  /* 全站唯一一张模糊遮罩：垫在内容下方，靠卡片的半透明底透出来。
     图由后端预模糊并缓存（HeroBlur），无 filter: blur；视差也只移动这一张。 */
  opacity: 0.6;
  pointer-events: none;
  -webkit-mask-image: linear-gradient(to bottom, #000 0%, #000 70%, transparent 100%);
  mask-image: linear-gradient(to bottom, #000 0%, #000 70%, transparent 100%);
}

/* ===== hero + 动作栏 =====
   hero 画面保持清晰（MetaWorkHero 里不加任何模糊）；唯一那张模糊遮罩是页面级
   .work-page-ambient，动作栏只靠半透明底色让它透上来。
   2026-12-02 用户「action hero tab 最底下的显示页面之间的间隔调整为 0」：
   hero / 动作栏 / tab 区三块**紧贴**，不再留 8px 缝 —— 卡片之间靠 1px 描边分隔，
   与全站「卡片之间只使用 border 间隔」的口径一致。 */
.work-glass {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 0;
}

/* ===== 滚动容器（2026-12-02 重写）=====
   原来它落在内层 n-split 的 pane1 里，pane 是 `overflow: hidden` 的普通块（不定高），
   所以当时必须写死 height:100% 才能滚（否则内容撑高后被裁掉、滚轮不动）。
   现在 n-split 整块移除，滚动容器是页面根的直接 flex 子项，
   h-full + min-h-0 + overflow-y-auto 就够了（类名 work-scroll，见模板）。
   overflow-x-hidden 仍要保留：遮罩外扩过 27px，去掉就会有横向滚动条。

   2026-12-02 用户「work界面scroll隐藏」：这一层**不挂 scrollbar-theme**，
   于是 global.css 的全局规则（width/height 0 + display none）生效，滚动条完全不画；
   滚动能力本身不受影响（overflow-y-auto 还在，滚轮 / 触控板 / 键盘都照常），
   内容边缘的位置由 v-scroll-fade 的渐隐提示"这里还能滚"。 */
.work-scroll {
  scrollbar-width: none;
}

.work-scroll::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
  height: 0 !important;
}

.work-glass :deep(.work-hero) {
  position: relative;
  z-index: 4;
}

.work-glass :deep(.work-topbar) {
  position: relative;
  z-index: 1;
}

/* ===== 作品信息 tab：三栏（左信息表 / 中简介与短评 / 右评分与入口）=====
   参考用户 2026-12-02 给的 VNDB 作品页截图：「排版可以参考这张」——
   · 左窄栏是**贴边信息表**（label 灰字在左、值在右，不用 n-descriptions 的框线，
     VNDB 那张就是纯文本两列，更安静、也更能容纳多行平台/语言列表）；
   · 中主栏最宽：简介是这一页的主角，可展开/收起；
   · 右窄栏放评分星与"确认性"事实 + 原始页面入口。

   背景：用户 2026-12-02「作品信息界面不使用全透明背景卡片」，随后补充「作品信息卡片75透明度」——
   三栏走的是和全站玻璃卡片同一条 75% 半透明规则（见 .works-page--glass 那段）。

   ⚠️ 断点用**容器查询**而不是 @media（用户 2026-12-02：「前端@media属性适配
   检查缩放软件窗口大小导致作品信息排版变更问题」）：
   · 这台机器 devicePixelRatio = 1.25（见 PROJECT_CONTEXT §1.2），物理 1400px 的窗口
     报给 CSS 的视口只有 1120px —— 用 @media 时明明还很宽就已经塌成两栏；
   · 侧栏折叠（72）↔ 展开（250）也会改内容区可用宽度 178px，@media 完全看不见这件事。
   容器查询量的是这一页内容区的真实宽度，缩放、侧栏、窗口三种变化都是同一条判据。 */
.work-info-host {
  container-type: inline-size;
  container-name: workinfo;
  display: flex;
  flex-direction: column;
  flex: 1 1 auto;
  min-height: 0;
}

/* 2026-12-02 用户「右边卡片高度与软件卡片窗口高度相同」：
   信息面板撑满 tab 面板的剩余高度（这一层是 flex 子项，h-full 才能量到确定高度），
   左右两栏都等于这个高度；内容超出时各自内部滚，页面本身不滚。 */
.work-info-layout {
  flex: 1 1 auto;
  min-height: 0;
}

.work-info-layout {
  grid-template-columns: 240px minmax(0, 1fr);
  grid-template-areas: 'aside main';
  /* 2026-12-02 用户「去除第三张卡片」：右栏（评分/事实/入口）已删除，
     现在就是「左信息表 + 右简介与短评」两栏；评分上移到「简介」标题行。
     gap 为 0，两栏紧贴、靠各自 1px 描边分隔（与全站口径一致）。

     等高：行高**只由右栏决定**（左栏是绝对定位，不参与行高计算），
     左栏再用 inset 铺满这一行、内部自己滚（用户 2026-12-02：
     「保持左侧卡片与右侧卡片高度一致 左侧卡片内部添加 scroll 但不显示」）。
     为什么不用 align-items: stretch + overflow —— 那样左栏的内容仍会参与
     auto 行高计算，行被左栏撑高，左栏就永远不需要滚，等于没做。 */
  display: block;
  position: relative;
  gap: 0;
  min-height: 0;
}

/* 布局改为 block 之后，两栏用绝对定位排：
   右栏（main）留在正常流里决定高度，左栏（aside）用 inset 固定在那一行左侧。
   宽度用 --aside-w 变量，断点只改这一个值。 */
.work-info-layout {
  --aside-w: 240px;
}

.work-info-main {
  margin-left: var(--aside-w);
  border-left-width: 0;
  /* 撑满 .work-info-layout 的确定高度（父级是 block + 定了高度），
     这样右卡片与窗口高度一致，超出部分自己滚。 */
  height: 100%;
}

.work-info-aside {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  width: var(--aside-w);
}

/* 两栏共用的卡片外壳：直角、1px 描边、底色与其他 tab 的卡片同一口径。
   用户 2026-12-02 两轮口径合起来是：**不要全透明**，但要「75 透明度」——
   也就是和全站玻璃卡片一样的 color-mix(bg-card 75%, transparent)，
   让底层那张 hero 氛围遮罩能淡淡透上来，而不是完全盖死或完全透明。 */
.work-info-aside,
.work-info-main {
  min-width: 0;
  padding: 14px 16px;
  border: 1px solid var(--color-border-light);
  /* 2026-12-17 用户第 7 条：work 界面卡片保持方角（自绘卡片容器显式声明） */
  border-radius: 0;
  background: var(--color-bg-card);
}

/* 两栏紧贴：中间只留一条 1px 分隔（由左栏的右描边提供，右栏的左描边去掉，
   否则会看到两条 1px 挨在一起、像 2px 粗线）。 */
.work-info-aside {
  border-right: 1px solid var(--color-border-light);
}

.work-info-main {
  border-left-width: 0;
}

/* 玻璃效果开启时：与 .n-card 同一条 75% 半透明规则（见文件末尾 tab 区那段） */
.works-page--glass .work-info-aside,
.works-page--glass .work-info-main {
  background: color-mix(in srgb, var(--color-bg-card) 75%, transparent);
}

/* ===== 左栏 =====
   2026-12-02 用户：「保持左侧卡片与右侧卡片高度一致 左侧卡片内部添加 scroll 但不显示」
   —— 两栏靠 grid 的 stretch 等高（行高 = 两栏里更高的那个），
   左栏自己不参与撑高，而是 overflow-y:auto 在自己的高度里滚；
   滚动条完全不画（display:none + scrollbar-width:none），
   与整页 .work-scroll 的处理保持同一口径。 */
.work-info-aside {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
}

.work-info-aside::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
}

/* 信息表：label 定宽灰字 + 值可换行（与 VNDB 那张的两列口径一致） */
.work-info-table {
  display: grid;
  grid-template-columns: 64px minmax(0, 1fr);
  gap: 6px 10px;
  margin: 0;
}

.work-info-table dt,
.work-info-facts dt {
  font-size: 11px;
  line-height: 1.6;
  color: var(--color-text-tertiary);
}

.work-info-table dd,
.work-info-facts dd {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.work-info-block {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.work-info-block-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 11px;
  color: var(--color-text-tertiary);
}

/* 同社团作品：一行一个「名字 + 年份」，长名字省略号截断 */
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

.work-info-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: var(--color-text-tertiary);
}

/* ===== 中栏：简介 / 作品信息表 / 短评 ===== */
.work-info-main {
  display: flex;
  flex-direction: column;
  gap: 20px;
  /* 2026-12-02「右边卡片高度与软件卡片窗口高度相同」：
     右卡片高度固定在窗口高度上（由 .work-info-layout 撑满），
     内容超出时**卡片内部滚**，滚条同左栏一样不显示（见页首 .work-scroll 的口径）。 */
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
}

.work-info-main::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
}

.work-info-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}

.work-info-section-head {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 22px;
}

.work-info-heading {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--color-text-primary);
}

/* 标题后面那个小号计数（VNDB 里是「出场角色 10」那种） */
.work-info-count {
  margin-left: 4px;
  font-size: 12px;
  font-weight: 400;
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

/* 简介正文：保留换行；收起态只显示前 8 行（用 line-clamp，不用 max-height，
   免得"展开"后仍被高度卡住） */
.work-info-text {
  margin: 0;
  font-size: 13px;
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

/* ===== 右栏：评分 / 事实 / 入口 ===== */
.work-info-side {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

/* 「简介」标题行右侧的评分区（2026-12-03 改版）：
   左「我的评价」（可点星）+ 分隔线 + 右「网上评分」（只读星）。
   横向一行、窄了自动换行，整体靠右推（margin-left:auto），与标题同基线。 */
.work-info-ratings {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  margin-left: auto;
}

/* 每一颗「评分」是一组：标签 + 星 + 分数 */
.work-info-rating-group {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

/* 我的评价那一组用品牌色标签区分开（它就是"用户自己"的东西）；
   网上评分保持中性灰标签 —— 两者不能长得一样，否则分不清哪颗能点。 */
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

/* 两组之间的竖线 */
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

.work-info-facts {
  display: grid;
  grid-template-columns: 64px minmax(0, 1fr);
  gap: 6px 10px;
  margin: 0;
}

.work-info-open-btn {
  width: 100%;
}

/* 「打开 xxx 作品页」：来源图标紧挨来源名，与前后文字同一行居中对齐 */
.work-info-open-label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

/* 短评正文：保留换行、允许长文自己滚（与简介同一套排版口径，字号略小、更"笔记"一点） */
.work-review-text {
  margin: 0;
  font-size: 13px;
  line-height: 1.8;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-height: 320px;
  overflow-y: auto;
  padding-right: 8px;
}

/* 窄窗口：两栏保持（2026-12-02 用户「保持左侧卡片与右侧卡片高度一致」之后，
   两栏是最稳定的形态）；内容区小于 720px 时整列堆叠。
   ⚠️ 断点按**内容区宽度**（容器查询）而不是视口宽度：这台机器 DPR=1.25，
   物理 1400px 的窗口只有 1120px 的 CSS 视口，@media 会在「还很宽」时提前塌掉。 */
@container workinfo (max-width: 719px) {
  /* 堆叠：左栏回到正常流（不再绝对定位），两栏各自按内容高，
     此时不需要"等高 + 内部滚"，也就不必保留 max-height 之类的限制。 */
  .work-info-layout {
    --aside-w: 100%;
    display: flex;
    flex-direction: column;
  }

  .work-info-aside {
    position: static;
    width: 100%;
    max-height: none;
    overflow: visible;
    border-right: 0;
    border-bottom-width: 1px;
  }

  .work-info-main {
    margin-left: 0;
    border-left-width: 1px;
  }

  .work-info-open-btn {
    width: 100%;
  }
}

/* 回落：不支持容器查询的引擎（正常不会遇到，WebView2 早支持了）。
   两栏本来就是默认布局，这里只重复一遍防呆。 */
@supports not (container-type: inline-size) {
  @media (max-width: 720px) {
    .work-info-layout {
      --aside-w: 100%;
      display: flex;
      flex-direction: column;
    }

    .work-info-aside {
      position: static;
      width: 100%;
      max-height: none;
      overflow: visible;
      border-right: 0;
      border-bottom-width: 1px;
    }

    .work-info-main {
      margin-left: 0;
      border-left-width: 1px;
    }
  }
}

/* ===== tab 区：紧凑排布（2026-11-25）=====
   tab 条 / 内容卡片都不再各自铺遮罩，只把底色做半透明 —— 让页面底层唯一那张
   .work-page-ambient 透上来（用户：「不使用多张遮罩」）。
   · tab 条左右各留 12px —— 第一个 tab 标签不贴边（用户：「第一个 tab 标签有左间隔」）；
   · 紧凑排布：去掉 naive pane 默认的 12px 上内边距。 */
.work-tabs-wrap {
  position: relative;
  isolation: isolate;
  /* 2026-12-02：「右边卡片高度 = 窗口高度」——
     tab 区吃掉 hero 与动作栏之外的全部剩余高度，面板再层层撑满（下面几条）。 */
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.work-tabs {
  position: relative;
  z-index: 1;
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* naive 的 .n-tabs 内部结构是 nav + pane-wrapper + pane，
   要让 pane 撑满剩余高度，这三层都得是 flex 列并允许收缩。 */
.work-tabs :deep(.n-tabs-pane-wrapper) {
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.work-tabs :deep(.n-tab-pane) {
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
  /* 2026-12-02 用户「action hero tab 最底下的显示页面之间的间隔调整为 0」：
     naive 默认的 pane 上内边距归零，面板内容自己也不再加上边距。 */
  padding-top: 0;
}

/* 面板里的一级容器（作品信息的两栏 / 其余 tab 的卡片栈）同样撑满 pane */
.work-tabs :deep(.n-tab-pane > *) {
  flex: 1 1 auto;
  min-height: 0;
}

/* 「游戏统计」「编辑」这两个 tab 是一列卡片，内容天然可能超过窗口高度：
   2026-12-02 用户「游戏统计 编辑界面 没有scroll」——
   整页改成固定高度后（窗口高 = 卡片高），这两个面板必须自己滚，
   否则下面的卡片直接被 pane 的 overflow 裁掉、看不见也够不着。
   滚动条同样不显示（与 .work-scroll / 信息页两栏同一口径）。 */
.work-pane-scroll {
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
}

.work-pane-scroll::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
}

/* tab 条：仿截图二 —— 整条底部一条极淡的分隔线，选中项下方一条 2px 品牌色下划线。
   控件外观（字色/字重/间距/下划线色）在 styles/naiveTheme.ts 的 Tabs 段，这里只补「整条底线」
   （naive 的 line 类型默认不画整条横线）。 */
.work-tabs :deep(.n-tabs-nav-scroll-content) {
  border-bottom: 1px solid var(--color-border-light);
}

/* tab 面板：2026-12-02 用户「action hero tab 最底下的显示页面之间的间隔调整为 0」——
   hero / 动作栏 / tab 条 / tab 内容全部紧贴，naive 默认的 pane 上内边距也归零，
   面板内容自己也不再加上边距（模板里 pt-1 已去掉）。 */

/* tab 选择后的内容卡片：只做半透明底，让底层唯一那张遮罩透上来
   （不用 backdrop-filter —— 滚动时逐帧重采样背景会卡）。
   2026-11-28 起只有 .works-page--glass（当前明暗模式勾了玻璃效果）才半透明；
   关掉时保持卡片自己的实色底，不做"透一层空背景"。 */
.works-page--glass .work-tabs :deep(.n-tab-pane .n-card) {
  background: color-mix(in srgb, var(--color-bg-card) 75%, transparent);
}

/* tab 条：卡片底同样半透明（让唯一遮罩透出来），左右 12px 内边距。
   标签文字、下划线等 UI 本身不受影响；外观仍由 naiveTheme 的 Tabs 段提供。 */
.work-tabs :deep(.n-tabs-nav) {
  padding: 2px 12px 0;
  background: color-mix(in srgb, var(--color-bg-card) 75%, transparent);
}

.works-page--glass .work-tabs :deep(.n-tabs-nav) {
  background: color-mix(in srgb, var(--color-bg-card) 75%, transparent);
}

</style>
