<!-- frontend/src/views/LibraryPage.vue
     游戏库（/library）：把"抓过的作品"当成一个可浏览的收藏夹。
     交互（用户明确要求）：
       - 封面横向排列成网格；
       - 名称平时不占地方，鼠标悬停时用半透明面板从下往上淡入；
       - 点封面进入「作品库」详情页（/works，复用原页面，点谁就加载谁）；
       - **卡片上没有任何操作按钮**（用户 2026-11-23 要求）：删除等操作只在
         「批量操作」模式下的操作栏里出现，操作栏展开在刷新按钮所在的那张卡里；
         进入批量模式后点封面 = 选中（选中态是封面内侧一圈品牌色描边）；
       - **「添加游戏」入口在顶栏「游戏库」卡片里**（2026-11-23 起去掉网格末尾的圆形加号），点它弹出「添加游戏」窗（「扫描添加」扫 Steam 库 / 本地文件夹，点名字即去搜索；「手动搜索」是原来的搜索流程）
         （原来顶栏的「搜索」按钮与网格末尾的圆形加号都已移除）。
     数据全来自本地库（stores/libraryStore.ts → libraryApi.list），列表本身不发网络请求，
     断网也能看；封面是后端读文件转成的 base64 data URL（WebView 里一定显示得出来）。 -->
<template>
  <div
    v-scroll-fade
    data-file-drop-target
    class="lib-page scroll-fade w-full mx-auto h-full min-h-0 overflow-y-auto scrollbar-theme select-text"
  >
    <div class="lib-body flex flex-col gap-4 pb-2 pr-2">
        <!-- ── 最近游玩队列（2026-12-10 用户要求：「library界面 header使用最近游玩的游戏
             队列排序 显示队列顶部游戏 容量为5 header使用hero 圆角边框 左下角开始游戏」）。

             ⚠️ 位置：用户明确「hero图像在游戏库上方」——所以它在最顶部，是整页的 header，
                而不是"顶栏卡片下面的一块内容"。页面自上而下现在是：
                hero 轮播 → 「游戏库」标题卡片（数量/刷新/添加/批量）→ 封面网格。
                队列为空（一次都没启动过）时组件自己显示说明，不占额外的高度逻辑。 -->
        <LibraryHeroCarousel />

    <!-- ── 顶部工具条（2026-12-14 重构）────────────────────────────────────────
         用户要求「将原本的游戏库所在卡片删去 原位置左侧支持库内搜索功能
         原游戏库所在卡片位置右侧 添加筛选游戏功能」。

         所以原来那张「游戏库」标题卡片**整张删掉**了，换成一条**无卡片的裸工具条**：
           左侧：搜索框（flex-1，回车才搜，右侧带清除按钮）+ 已入库/已筛出数量小字
           右侧：刷新 / 添加游戏 / 批量操作三个图标按钮 + 筛选按钮（带条件数徽标）

         为什么不做成带外框的第二张卡片：卡片本来就是为了装「游戏库」这个标题，
         标题没了之后卡片只剩一条空壳；而且 hero 与网格之间会多出一条边框，
         视觉重量与原来的卡片一样重，等于什么都没省（用户选的就是「完全不用卡片」）。

         进入批量模式后，数量小字换成「已选 N 款」，三个图标按钮里的「批量操作」
         换成「退出批量」—— 与原来的替换逻辑一致，不额外占行。

         ⚠️ 图标按钮为什么保留 text 形态而不是做成 n-button circle：
             圆按钮在 30px 行高里会显得比搜索框高，整行对不齐。text 形态的
             三条按钮天然与 34px 的搜索框居中对齐，也延续了原来这一行的观感。 -->
    <div class="lib-toolbar">
      <!-- 搜索框：胶囊形 + 淡色背景（仿参考 UI）。回车才搜，clearable 自带右侧清除按钮。 -->
      <n-input
        v-model:value="searchText"
        class="lib-search"
        type="text"
        size="medium"
        round
        clearable
        placeholder="搜索游戏…"
        aria-label="库内搜索"
        @keyup.enter="submitLibrarySearch"
        @clear="submitLibrarySearch"
      >
        <template #prefix>
          <span class="i-lucide-search icon-sm text-tertiary" aria-hidden="true" />
        </template>
      </n-input>

      <!-- 数量：批量模式下显示选择进度，平时显示「可见 / 总数」。
           ⚠️ 为什么平时也要显示"筛出 N / 共 M"而不只是总数：用户开着筛选时
           最容易以为"库里的东西丢了"，把分母明确写出来就没有这个疑问。 -->
      <span v-if="batchMode" class="lib-count">
        点击封面选择 · 已选
        <span class="text-primary font-medium tabular-nums">{{ selectedCount }}</span>
        款
      </span>
      <span v-else class="lib-count">
        <template v-if="filterActive">
          <span class="text-primary font-medium tabular-nums">{{ visibleWorks.length }}</span>
          <span class="text-tertiary"> / {{ library.count }} 款</span>
        </template>
        <template v-else>
          已入库 <span class="text-primary font-medium tabular-nums">{{ library.count }}</span> 款
        </template>
      </span>

      <!-- 右侧按钮组：仿截图 —— 浅色底图标按钮（刷新 / 批量 / 筛选）+ 带图标与文字的「添加游戏」下拉 -->
      <div class="lib-toolbar-actions">
        <n-tooltip trigger="hover">
          <template #trigger>
            <n-button
              :style="toolButtonStyle"
              :disabled="library.loading"
              aria-label="刷新游戏库"
              @click="library.refresh"
            >
              <template #icon>
                <span class="i-lucide-refresh-cw icon-sm" aria-hidden="true" />
              </template>
            </n-button>
          </template>
          {{ library.loading ? '刷新中…' : '刷新游戏库' }}
        </n-tooltip>

        <n-tooltip v-if="!batchMode" trigger="hover">
          <template #trigger>
            <n-button
              :style="toolButtonStyle"
              :disabled="!visibleWorks.length"
              aria-label="批量操作"
              @click="enterBatch"
            >
              <template #icon>
                <span class="i-lucide-list-checks icon-sm" aria-hidden="true" />
              </template>
            </n-button>
          </template>
          批量操作
        </n-tooltip>
        <n-tooltip v-else trigger="hover">
          <template #trigger>
            <n-button :style="toolButtonStyle" aria-label="退出批量操作" @click="exitBatch">
              <template #icon>
                <span class="i-lucide-x icon-sm" aria-hidden="true" />
              </template>
            </n-button>
          </template>
          退出批量操作
        </n-tooltip>

        <n-badge
          :value="filterActiveCount"
          :max="99"
          :offset="[2, -2]"
          class="lib-filter-badge"
        >
          <n-tooltip trigger="hover">
            <template #trigger>
              <n-button
                :style="toolButtonStyle"
                class="lib-filter-btn"
                :class="{ 'lib-filter-btn--on': filterActiveCount > 0 }"
                aria-label="筛选游戏"
                @click="filterOpenDrawer"
              >
                <template #icon>
                  <span class="i-lucide-sliders-horizontal icon-sm" aria-hidden="true" />
                </template>
              </n-button>
            </template>
            {{ filterActiveCount > 0 ? `筛选游戏（已启用 ${filterActiveCount} 项条件）` : '筛选游戏' }}
          </n-tooltip>
        </n-badge>

        <n-dropdown
          v-model:show="addMenuOpen"
          trigger="click"
          placement="bottom-end"
          :options="addGameMenuOptions"
          :render-label="renderRichDropdownRow"
          @select="handleAddGameMenuSelect"
        >
          <n-button
            :style="addGameButtonStyle"
            class="dropdown-trigger"
            data-dropdown-trigger
            aria-label="添加游戏"
          >
            <template #icon>
              <span class="i-lucide-plus icon-sm" aria-hidden="true" />
            </template>
            <span class="lib-add-game-label">添加游戏</span>
            <!-- 箭头随菜单开合上下旋转（2026-12-17 用户第 1 条） -->
            <span
              class="i-lucide-chevron-down icon-xs ml-1 lib-add-game-arrow"
              :class="{ 'lib-add-game-arrow--open': addMenuOpen }"
              aria-hidden="true"
            />
          </n-button>
        </n-dropdown>
      </div>
    </div>

      <!-- 读取/删除失败统一走 toast（libraryStore 里弹） -->

      <!-- ── 网格（整页滚动改造后，网格不再自己开滚动，跟着外层容器一起滚） ──
           2026-12-13：这一行加 ref，供批量操作长条测量「内容区右边缘到视口右侧还剩多少」。
           **不再因为批量条而改这一行的任何样式**（曾用 padding-right 让位，
           结果批量模式一出现封面就轻微重排，用户明确要求改掉）。
           批量条是 fixed 浮层，不参与这层布局。 -->
      <div
        ref="gridRowEl"
        class="flex gap-4"
      >
        <div class="flex-1 min-w-0">
          <!-- 网格在外层渲染（空库/加载中也要占位）：加载中先铺骨架屏卡片，
               不再先闪一下「游戏库还是空的」再冒出内容（用户 2026-11-27 要求用 naive 的 Skeleton）。 -->
          <div class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3" :class="{ 'lib-batch-mode': batchMode }">
            <!-- 数据加载中的骨架屏：与真实封面同比例（2:3）、同间距 -->
            <template v-if="library.loading && !library.works.length">
              <div v-for="i in 12" :key="`lib-skeleton-${i}`" class="lib-skeleton">
                <n-skeleton height="100%" :sharp="true" />
              </div>
            </template>
            <!-- 一张卡片 = 一个封面按钮（**卡片上不再有任何操作按钮**，用户要求）。
                 封面统一 2:3 等比裁切（Steam / DLsite / 以后所有来源都一样）：
                 Steam 的 library_600x900 本身就是 2:3，DLsite 的 4:3 图会被 object-cover 居中裁掉两边。
                 批量模式：点卡片 = 选中 / 取消选中（不再进详情）；左上角出现方形勾选框、
                 未选中的卡片压暗去饱和（「进入批量操作后卡片样式变化」），
                 选中时**边框与遮罩都用品牌色**。
                 平时：hover 轻微上浮 + 封面放大 + 底部名称浮层（仿 Steam 库卡片），
                 点击从指针位置扩散一圈水纹（lib-ripple）。 -->
            <div v-for="item in visibleWorks" :key="itemKey(item)" class="group relative">
              <button
                type="button"
                class="lib-card relative block w-full overflow-hidden rounded-[16px] bg-secondary cursor-pointer p-0"
                :class="{ 'lib-selected': isSelected(item) }"
                :aria-label="
                  batchMode
                    ? `${isSelected(item) ? '取消选择' : '选择'}「${item.name}」`
                    : `打开「${item.name}」的作品详情`
                "
                :aria-pressed="batchMode ? isSelected(item) : undefined"
                @click="handleCardClick(item, $event)"
                @contextmenu="handleCardContextMenu(item, $event)"
              >
                <span class="lib-card-media block w-full aspect-[2/3]">
                  <img
                    v-if="library.coverFor(item)"
                    :src="library.coverFor(item)"
                    :alt="item.name"
                    class="lib-card-img w-full h-full object-cover"
                    draggable="false"
                  />
                  <span v-else class="flex-center w-full h-full text-muted">
                    <span class="i-lucide-image-off icon-lg" aria-hidden="true" />
                  </span>
                </span>

                <!-- 名称浮层：hover 时从下方淡入（Steam 库卡片的信息面板） -->
                <span class="lib-card-caption" aria-hidden="true" :title="item.name">
                  {{ item.name }}
                </span>

                <!-- 批量模式的方形勾选框：未选为空框、选中填品牌色（卡片样式变化的提示） -->
                <span v-if="batchMode" class="lib-check" :class="{ 'lib-check--on': isSelected(item) }" aria-hidden="true">
                  <span v-if="isSelected(item)" class="i-lucide-check icon-xs" />
                </span>

                <!-- 选中遮罩：品牌色半透明铺满封面 + 居中勾选（与品牌色边框一起表达"已选中"）。
                     平时 opacity 0 且不接收指针事件，只在 .lib-selected 时浮现。
                     ⚠️ 类名不能叫 lib-mask：搜索弹窗的全屏遮罩已经是这个名字。 -->
                <span class="lib-select-mask" aria-hidden="true">
                  <span class="i-lucide-check icon-lg" />
                </span>

              </button>
            </div>
          </div>

          <!-- 空态（2026-12-14 拆成两种）：
               · 库里真的没有作品 → 「游戏库还是空的」+ 引导去添加；
               · 库里有作品但被搜索/筛选筛没了 → 「没有符合条件的游戏」+ 一键清除条件。
                 这两种必须分开：混在一起的话，用户筛出 0 条会以为**库被清空了**。 -->
          <n-empty
            v-if="library.works.length && !visibleWorks.length && !library.loading"
            class="py-8"
            :description="filterActive ? '没有符合条件的游戏' : '游戏库还是空的'"
          >
            <template #extra>
              <p v-if="filterActive" class="m-0 mb-3 text-xs text-tertiary max-w-[46ch] text-center">
                当前搜索词或筛选条件把 {{ library.works.length }} 款作品都筛掉了。
              </p>
              <n-button v-if="filterActive || searchText" size="small" @click="clearAllConditions">
                <template #icon>
                  <span class="i-lucide-rotate-ccw icon-xs" aria-hidden="true" />
                </template>
                清除搜索与筛选
              </n-button>
            </template>
          </n-empty>

          <n-empty
            v-else-if="!library.loading && !library.works.length"
            class="py-8"
            description="游戏库还是空的"
          >
            <template #extra>
              <p class="m-0 text-xs text-tertiary max-w-[46ch] text-center">
                点顶部工具栏的「添加游戏」：扫描 Steam 库 / 本地文件夹，也可以手动输入 RJ 编号或作品名；点开详情、再点「入库」才会收进这里。
              </p>
            </template>
          </n-empty>
        </div>
        <!-- 批量操作长条：**浮空的独立小卡片**（宽 56px、高随内容，贴着内容区右外侧那条留白）。
             **不挤压网格**：它只在批量模式下出现，宽度由网格那一列自己让出来 —— 见下面
             .lib-batch-panel 的注释（这一段 2026-12-13 改过定位方案）。
             用户 2026-11-23 要求「在游戏库字样下方游戏卡片右侧显示 并且使用长条浮空设计
             作为独立卡片弹出」「不遮盖现有ui」「不挤压现有ui」「太宽了 遮挡住了ui」；
             2026-12-13 又报「批量操作的弹出框在窗口不同大小可能被遮挡 修改 同时css样式改为胶囊形状」。
             条内只放得下图标：标题图标 + 已选数量 + 全选 / 删除 / 退出三个图标按钮，
             文字说明走 title / aria-label；选中与否由卡片自己的品牌色边框 + 遮罩表达。 -->
        <Transition name="lib-drawer">
          <!-- ⚠️ 必须 Teleport 到 body（2026-12-14 修「大窗口下胶囊只显示部分」）。
               根因：这一页的滚动容器 `.lib-page.scroll-fade` 同时有
               `overflow-y: auto`（→ overflow-x 被算成 auto/hidden）和 `mask-image`
               （scroll-fade 的边缘渐隐），两者都会把**内部 position:fixed 的后代裁到自己的
               边界内**。而胶囊的 right 是相对**视口**算的，大窗口下内容区只有 1280 宽、
               居中后外侧留白在滚动容器之外 —— 胶囊右半边就伸出了滚动容器，被整条切掉。
               实测 1920 窗口：胶囊 CSS 范围 1602~1657.6，滚动容器右边缘 1636，
               像素扫描只能画到 ~1634，右边 21.6px 直接消失（竖向滚动条位置正好也压在那里）。
               getBoundingClientRect 看不出这个问题 —— 它返回的是布局盒，不是被裁剪后的可见区域。
               Teleport 出去后胶囊不再有裁剪祖先，fixed 才真正按视口定位。 -->
          <Teleport to="body">
            <aside
              v-if="batchMode"
              ref="batchPanelEl"
              class="lib-batch-panel"
              :style="batchPanelStyle"
              aria-label="批量操作"
              title="批量操作：点击封面选择作品"
            >
            <span class="i-lucide-list-checks icon-sm text-brand flex-center" aria-hidden="true" />

            <p class="lib-batch-count" :title="`已选 ${selectedCount} / ${library.count}`">
              <span class="lib-batch-num">{{ selectedCount }}</span>
              <span class="lib-batch-total">/{{ library.count }}</span>
            </p>

            <!-- 操作竖向排布（用户要求）：全选 / 删除所选 / 退出 -->
            <div class="lib-batch-actions">
              <n-tooltip placement="left" :delay="300">
                <template #trigger>
                  <n-button
                    size="small"
                    quaternary
                    :disabled="!library.count || library.removing"
                    :aria-label="allSelected ? '取消全选' : '全选'"
                    @click="toggleSelectAll"
                  >
                    <template #icon>
                      <span :class="allSelected ? 'i-lucide-square-check-big' : 'i-lucide-square'" class="icon-sm" aria-hidden="true" />
                    </template>
                  </n-button>
                </template>
                {{ allSelected ? '取消全选' : '全选' }}
              </n-tooltip>

              <n-popconfirm
                positive-text="删除"
                negative-text="取消"
                :positive-button-props="{ type: 'error' }"
                @positive-click="handleBatchDelete"
              >
                <template #trigger>
                  <n-button
                    size="small"
                    quaternary
                    type="error"
                    :disabled="!selectedCount || library.removing"
                    :loading="library.removing"
                    aria-label="删除所选"
                  >
                    <template #icon>
                      <span class="i-lucide-trash-2 icon-sm" aria-hidden="true" />
                    </template>
                  </n-button>
                </template>
                删除选中的 {{ selectedCount }} 款游戏？封面文件也会一并删除。
              </n-popconfirm>

              <n-tooltip placement="left" :delay="300">
                <template #trigger>
                  <n-button size="small" quaternary aria-label="退出批量操作" @click="exitBatch">
                    <template #icon>
                      <span class="i-lucide-x icon-sm" aria-hidden="true" />
                    </template>
                  </n-button>
                </template>
                退出批量
              </n-tooltip>
            </div>
            </aside>
          </Teleport>
        </Transition>
      </div>
      </div>

    <!-- ── 添加游戏弹窗（扫描添加 / 手动搜索）：改用 naive 的 n-modal ────────
         点遮罩不关闭（用户要求）：只有右上角 ✕ 与 Esc 能关。
         mask-style 里加一层模糊，保留原来「周围虚化、中间清晰」的观感。 -->
    <n-modal
      v-model:show="searchOpen"
      preset="card"
      title="添加游戏"
      :mask-closable="false"
      :style="{ width: 'min(680px, 92vw)' }"
      :mask-style="{ backdropFilter: 'blur(8px)' }"
      class="add-game-modal"
      :content-style="{ display: 'flex', flexDirection: 'column', minHeight: 0, flex: '1 1 auto', overflow: 'hidden' }"
    >
      <div
        class="flex min-h-0 flex-1 flex-col gap-4"
        :class="addMode === 'manual' ? 'overflow-hidden' : 'overflow-y-auto scrollbar-theme pr-1'"
      >
        <!-- 添加方式由「添加游戏」下拉菜单锁定（2026-12-17 用户第 3 条）：
             点手动搜索就只能手动搜索，点从 Steam/本地文件夹导入就只能扫描，弹窗内不再提供切换。 -->

        <!-- 扫描添加：扫出来的名字点一下就进搜索（名字同时会写进手动搜索的输入框） -->
        <ScanPanel v-if="addMode === 'scan'" class="min-h-0" @detail="openScanResult" />

        <!-- 手动搜索（2026-12-17 用户第 5 条重排，贴近 library 工具条）：
             数据源互斥且以后会新增来源 → 下拉框（带来源图标，选项来自 LIBRARY_SOURCES）；
             搜索框 = 大号胶囊；候选列表 = 大尺寸行 + 圆角卡片 + 分页固定底部。 -->
        <template v-else>
          <div class="flex items-center gap-2.5 shrink-0">
            <!-- to="body"：naive 在 modal 里默认把下拉浮层挂到 modal 卡片内，
                 卡片 overflow:hidden 会把菜单裁成只剩第一项（2026-12-17 实测只看到 DLsite） -->
            <n-select
              class="manual-source-select shrink-0"
              to="body"
              :value="meta.manualSearchSource"
              :options="manualSourceOptions"
              size="large"
              :consistent-menu-width="false"
              :render-label="renderSourceOption"
              :disabled="meta.loading"
              aria-label="数据源"
              @update:value="(value: string) => meta.setManualSearchSource(value as LibrarySource)"
            />
            <MetaSearchBar
              class="flex-1 min-w-0"
              v-model="meta.keyword"
              :loading="meta.loading"
              @submit="submitSearch"
            />
          </div>
          <p class="m-0 shrink-0 text-sm text-tertiary leading-relaxed">{{ searchHint }}</p>
        </template>

        <!-- 搜索/分页/游戏库的一次性反馈全部走 toast（2026-11-25 用户要求） -->

        <!-- 候选：只显示当前选中数据源的结果（分页固定在卡片底部） -->
        <template v-if="addMode === 'manual' && manualResultVisible">
          <div class="flex min-h-[180px] flex-1 flex-col overflow-hidden rounded-[10px] border-theme bg-card">
            <div v-scroll-fade class="scroll-fade min-h-0 flex-1 overflow-y-auto scrollbar-theme">
              <MetaCandidateList
                :candidates="meta.searchCandidates"
                :covers="meta.candidateCovers"
                @select="chooseCandidate"
              />
              <!-- 选中的源还在路上、且一条候选都没有：铺骨架屏而不是「没有结果」 -->
              <div
                v-if="activePending && !activeCandidates.length"
                class="flex flex-col gap-2 p-4"
                aria-busy="true"
              >
                <n-skeleton v-for="i in 4" :key="`cand-skeleton-${i}`" height="44px" :sharp="true" />
              </div>
              <!-- 已结束、确实一条都没有才说"没搜到"（失败时已弹 toast，不重复） -->
              <p
                v-else-if="showNoResult && !activeCandidates.length"
                class="m-0 px-5 py-6 text-center text-xs text-tertiary"
              >
                没有搜索到结果：换个关键词再试。
              </p>
            </div>

            <!-- 分页只属于当前源；Steam 没有分页。
                 翻页改成顶部那条很细的「处理中」进度条（原来是常驻 loading toast，
                 2026-11-25 用户收紧 toast 口径后放回页面内，不再弹浮层）。 -->
            <div
              v-if="meta.searchCandidates.length && meta.searchPageCount > 1"
              class="shrink-0 border-t-theme-light px-3 py-3"
            >
              <n-progress
                v-if="meta.pageLoading || meta.multiSearching"
                class="mb-2"
                type="line"
                :percentage="100"
                processing
                :show-indicator="false"
                :height="2"
              />
              <MetaPager
                :page="meta.searchPage"
                :page-count="meta.searchPageCount"
                @change="meta.setSearchPage"
              />
            </div>
          </div>
        </template>
      </div>
    </n-modal>

    <!-- ── 封面右键菜单（2026-12-10 用户要求：「cover 添加定位 naive ui 下拉菜单
         选项包括开始游戏 游戏状态调整」，定位方式选定「鼠标右键在 cover 区域时出现下拉菜单」）。
         ⚠️ 挂在网格容器**外面**、整个页面根部：n-dropdown 的浮层是 teleport 到 body 的，
             但坐标 x/y 是相对视口的，与它挂在哪一层 DOM 无关；挂在根上是为了让
             "关掉菜单"这件事不被网格的滚动容器裁掉（滚出视口时浮层要跟着消失，见下面 watch）。 -->
    <LibraryContextMenu
      v-model:show="ctxMenu.show"
      :work="ctxMenu.work"
      :x="ctxMenu.x"
      :y="ctxMenu.y"
      @changed="handleContextChanged"
    />

    <!-- ── 筛选抽屉（2026-12-14 新增，右侧 n-drawer）────────────────────────
         草稿条件（draft）直接传进去改，点「应用」才拷到已应用（applied）上 ——
         侧栏里删掉的那张「游戏库」卡片位置右侧就是工具条上的「筛选」按钮。

         ⚠️ 抽屉自己会把 show 变化 emit 回来：关闭时要清掉草稿里的改动
             （用户没点应用就关掉，等价于放弃，下次打开应该看到的是生效中的条件）。
             这件事交给 closeDrawer 做（它会重新从 applied 拷一份）。 -->
    <LibraryFilterDrawer
      v-model:show="filterDrawerOpen"
      :draft="filterDraft"
      :applied="filterApplied"
      :works="library.works"
      :tag-options="tagOptions"
      @close="filterCloseDrawer"
      @apply="handleApplyFilter"
      @reset="handleResetFilter"
    />

  </div>
</template>

<script setup lang="ts">
import { computed, h, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { Events } from '@wailsio/runtime'
import { useRouter } from 'vue-router'
import {
  NBadge,
  NButton,
  NDropdown,
  NEmpty,
  NInput,
  NModal,
  NPopconfirm,
  NProgress,
  NRadioButton,
  NRadioGroup,
  NSelect,
  NSkeleton,
  NTooltip,
} from 'naive-ui'
import { useMetaStore } from '../stores/metaStore'
import { useLibraryStore } from '../stores/libraryStore'
import { useScanStore } from '../stores/scanStore'
import type { LibrarySource, LibraryWork } from '../services/libraryService'
import { toastError, toastSuccess } from '../utils/toast'
import { richOption, renderRichDropdownRow } from '../utils/dropdownMenu'
// 算法本身是独立函数（抽屉的实时预览也用同一份实现），这里直接引进来算网格
import { applyLibraryFilter, buildTagOptions, useLibraryFilter } from '../composables/useLibraryFilter'
import MetaCandidateList from '../components/meta/MetaCandidateList.vue'
import MetaPager from '../components/meta/MetaPager.vue'
import MetaSearchBar from '../components/meta/MetaSearchBar.vue'
import LibraryContextMenu from '../components/library/LibraryContextMenu.vue'
import LibraryFilterDrawer from '../components/library/LibraryFilterDrawer.vue'
import LibraryHeroCarousel from '../components/library/LibraryHeroCarousel.vue'
import ScanPanel from '../components/library/ScanPanel.vue'
import SourceIcon from '../components/ui/SourceIcon.vue'
import { LIBRARY_SOURCES, sourceMeta } from '../services/sources'

/** 「添加游戏」弹窗的两种方式：扫描添加（默认）/ 手动搜索（原搜索流程）；由下拉菜单锁定 */
type AddMode = 'scan' | 'manual'

/** 手动搜索数据源下拉选项：来自统一来源元数据表（未来加来源自动出现） */
const manualSourceOptions = LIBRARY_SOURCES.map((item) => ({ value: item.value, label: item.label }))

/** 数据源下拉的选中态/下拉项渲染：图标 + 名称（图标是本地打包的 SVG/PNG） */
function renderSourceOption(option: any) {
  const source = String(option?.value ?? '')
  return h('span', { class: 'manual-source-option' }, [
    h(SourceIcon, { source, size: 15 }),
    h('span', option?.label ?? ''),
  ])
}

const library = useLibraryStore()
const meta = useMetaStore()
const scan = useScanStore()
const router = useRouter()

/** 工具条浅底图标按钮 / 添加游戏按钮的内联主题变量（naive 会把按钮色写成内联变量，class 盖不住） */
const toolButtonStyle: Record<string, string> = {
  width: '36px',
  height: '36px',
  padding: '0',
  borderRadius: '10px',
  '--n-color': 'color-mix(in srgb, var(--color-bg-card) 88%, transparent)',
  '--n-color-hover': 'var(--color-bg-hover)',
  '--n-color-pressed': 'var(--color-bg-tertiary)',
  '--n-color-focus': 'var(--color-bg-hover)',
  '--n-text-color': 'var(--color-text-secondary)',
  '--n-text-color-hover': 'var(--color-text-primary)',
  '--n-text-color-pressed': 'var(--color-text-primary)',
  '--n-text-color-focus': 'var(--color-text-primary)',
  '--n-border': '1px solid color-mix(in srgb, var(--color-border) 55%, transparent)',
  '--n-border-hover': '1px solid var(--color-border)',
  '--n-border-pressed': '1px solid var(--color-border)',
  '--n-border-focus': '1px solid var(--color-border)',
}
const addGameButtonStyle: Record<string, string> = {
  ...toolButtonStyle,
  width: 'auto',
  padding: '0 14px',
  fontSize: '13px',
  fontWeight: '500',
  // 下拉触发器与 stats 的 n-select 对齐：hover/pressed/focus 不改变底色与描边，
  // 反馈只由「按下缩放 + 波纹」给出 —— 统一由 global.css 的 [data-dropdown-trigger] 变量锁回静息值。
}

/** 下拉菜单开合状态：控制「添加游戏」箭头上下旋转（2026-12-17 用户第 1 条） */
const addMenuOpen = ref(false)

/** 「添加游戏」下拉菜单（2026-12-17 用户第 2 条：从本地文件夹导入 与 从 Steam 导入 互换位置） */
const addGameMenuOptions = [
  richOption({
    key: 'manual',
    label: '手动搜索',
    description: '输入关键词搜索 DLsite / Steam / VNDB 作品',
    menuIcon: 'i-lucide-search',
  }),
  richOption({
    key: 'folder',
    label: '从本地文件夹导入',
    description: '选择 DLsite 游戏目录批量扫描添加',
    menuIcon: 'i-lucide-folder-open',
  }),
  richOption({
    key: 'steam',
    label: '从 Steam 导入',
    description: '扫描本机已安装的 Steam 库游戏',
    menuIcon: 'i-lucide-gamepad-2',
  }),
]

/** 点下拉菜单项：打开对应模式的添加弹窗 */
function handleAddGameMenuSelect(key: string | number) {
  if (key === 'manual') {
    openAddGame('manual')
    return
  }
  if (key === 'steam') {
    scan.setSource('steam')
    openAddGame('scan')
    return
  }
  if (key === 'folder') {
    scan.setSource('folder')
    openAddGame('scan')
  }
}

// ===== 库内搜索 / 筛选 / 排序（2026-12-14 新增）=====
//
// 状态与算法在 composables/useLibraryFilter.ts（含 localStorage 持久化）。
//
// ⚠️ 必须**解构到顶层**而不是 `const filter = useLibraryFilter()` 后用 filter.xxx：
//    setup 的返回对象会被 proxyRefs 包一层，只有**顶层绑定**的 ref 才会在模板里
//    自动解包、并且 v-model 能正常写回；嵌套在普通对象里的 ref 在模板里读到的是
//    Ref 对象本身（渲染出来是 "[object Object]"），v-model 也写不进去。
const {
  applied: filterApplied,
  draft: filterDraft,
  drawerOpen: filterDrawerOpen,
  activeCount: filterActiveCount,
  openDrawer: filterOpenDrawer,
  closeDrawer: filterCloseDrawer,
  applyDraft: filterApplyDraft,
  resetAll: filterResetAll,
  setQuery: filterSetQuery,
} = useLibraryFilter()

/**
 * 搜索框的**实时输入值**与已生效的搜索词是两回事：
 *   · 连续打字时网格不跟着每个字符跳 —— 停手 1500ms 后自动生效；
 *   · 回车 / 点清除按钮立即生效（用户 2026-12-18 口径「回车与清空都立即生效」）。
 * 提交时通过 filterSetQuery 落到已应用条件里（同时同步抽屉草稿与 localStorage）。
 */
const searchText = ref(filterApplied.query)
/** 搜索防抖计时器；回车/清空时先清掉它，避免 1.5 秒后又提交一次旧词 */
let searchDebounceTimer: ReturnType<typeof setTimeout> | undefined
/** 上一次真正提交的词：避免「提交后同步输入框」再次触发防抖提交同一句 */
let lastSubmittedQuery = filterApplied.query

/**
 * 网格真正渲染的列表：搜索 + 各维筛选 + 排序之后的结果。
 * 批量模式的「全选」「已选 N」也跟着它走 —— 用户看到几张就该能全选几张，
 * 不然"全选"会把筛掉的作品也一起删掉，那是灾难。
 */
const visibleWorks = computed(() => applyLibraryFilter(library.works, filterApplied))

/** 是否有任何筛选/搜索条件在生效（空态文案与文案分支都靠它） */
const filterActive = computed(() => filterActiveCount.value > 0)

/** 库里所有标签（带作品数），给抽屉的 chip 输入做下拉建议 */
const tagOptions = computed(() => buildTagOptions(library.works))

/**
 * 工具条搜索框提交（回车或点清除按钮）。
 *
 * ⚠️ 函数名带 Library 前缀：这个页面里已经有一个 `submitSearch`（「添加游戏」弹窗的
 * 联网搜索），两者同名会让 vue-tsc 报 TS2393 Duplicate function implementation。
 *
 * ⚠️ 这里必须同时更新 searchText：清除按钮点下去时 naive 会自己把 v-model 清空，
 * 但按 Esc / 键盘清空的情况不一定触发 @clear，所以统一在提交时对齐一次。
 * 反过来，从抽屉里「清除全部」也会把 applied.query 清掉，那时要由 watch 反向同步输入框
 * （见下面那段）。
 */
function submitLibrarySearch() {
  if (searchDebounceTimer !== undefined) {
    clearTimeout(searchDebounceTimer)
    searchDebounceTimer = undefined
  }
  filterSetQuery(searchText.value)
  lastSubmittedQuery = filterApplied.query
  // 提交后立刻同步一次：setQuery 会 trim，输入框里的前后空格顺手削掉
  searchText.value = filterApplied.query
}

/**
 * 输入停止 1500ms 后自动提交（2026-12-18 用户「改为停止输入后1.5秒」）。
 * 这里只监听**输入框自己的值**，不监听 applied.query —— 后者被提交/抽屉/清空改回时
 * 已有下面的反向 watch 同步，再走一次防抖只会制造一次多余的提交。
 */
watch(searchText, (value) => {
  if (searchDebounceTimer !== undefined) clearTimeout(searchDebounceTimer)
  // 清空立即生效（点 ✕ 走 @clear；键盘删空走这里），不等 1.5 秒
  if (!value.trim()) {
    submitLibrarySearch()
    return
  }
  searchDebounceTimer = setTimeout(() => {
    searchDebounceTimer = undefined
    if (searchText.value === value && value.trim() !== lastSubmittedQuery) submitLibrarySearch()
  }, 1500)
})

onUnmounted(() => {
  if (searchDebounceTimer !== undefined) clearTimeout(searchDebounceTimer)
})

/**
 * 抽屉里改了条件（含「清除全部」把搜索词清掉）之后，把搜索框的值跟回来。
 *
 * 不做这一步的话：用户在抽屉点「清除全部」，条件确实全清了，但工具条搜索框里
 * 还留着刚才的词 —— 界面自相矛盾（"有搜索词但结果没按它筛"），
 * 而且用户再按一次回车会把词又筛回去。
 */
watch(
  () => filterApplied.query,
  (value) => {
    if (searchText.value !== value) searchText.value = value
  },
)

/** 抽屉「应用」：把草稿整份拷进已应用（内部已含关抽屉），搜索框顺手同步 */
function handleApplyFilter() {
  filterApplyDraft()
  searchText.value = filterApplied.query
}

/** 抽屉「清除全部」：立刻生效（用户点这个按钮就是要恢复全量），草稿也一起清 */
function handleResetFilter() {
  filterResetAll()
  searchText.value = ''
}

/**
 * 空态里的「清除搜索与筛选」：搜索框与所有条件一起清空，并退出批量模式。
 *
 * 批量模式要一起退出：那时网格是空的，留在批量模式下用户只能点"退出批量"，
 * 而这个按钮的语义就是"回到能看见东西的状态"。
 */
function clearAllConditions() {
  if (batchMode.value) exitBatch()
  filterResetAll()
  searchText.value = ''
}

/**
 * 翻页加载提示：2026-11-25 用户收紧 toast 口径后不再弹浮层，
 * 改为分页条上方一条 2px 的「处理中」进度条（见模板），加载期间不打断视线。
 */

/** 当前选中数据源的输入提示（未知来源用元数据表里的说明兜底，未来加源不用改这里） */
const searchHint = computed(() => {
  switch (meta.manualSearchSource) {
    case 'steam':
      return 'Steam：按游戏名搜索（最多 10 个候选，无分页）；点「详情」核对后再入库。'
    case 'vndb':
      return 'VNDB：按标题 / 别名搜索（每页 10 条），也可输入 v17 或纯数字 17 精确抓取；点「详情」核对后再入库。'
    case 'dlsite':
      return 'DLsite：支持作品名模糊搜索与 RJ / RE / VJ 编号精确抓取；点「详情」核对后再入库。'
    default: {
      const item = sourceMeta(meta.manualSearchSource)
      return `${item.label}：${item.description}；点「详情」核对后再入库。`
    }
  }
})

/** 一张卡片的唯一 key（编号在两个来源里可能重复，所以带上 source） */
function itemKey(item: Pick<LibraryWork, 'source' | 'workId'>): string {
  return `${item.source}:${item.workId}`
}

/** 搜索弹窗开关 */
const searchOpen = ref(false)
/** 弹窗当前方式：默认手动搜索；扫描菜单项会直接以 scan 模式打开 */
const addMode = ref<AddMode>('manual')

/** 当前来源的候选是否已经进入可见阶段（还在搜或已结束） */
const manualResultVisible = computed(() => meta.multiSearching || meta.searchSettled)

/** 当前来源是否还在返回中（候选区据此铺骨架而不是「没结果」） */
const activePending = computed(() => meta.multiSearching && !meta.searchSettled)

/** 当前来源已有的候选（判断"是否真的没结果"用） */
const activeCandidates = computed<unknown[]>(() => meta.searchCandidates)

/** 已结束、确实一条都没有、且没有失败（失败已弹过 toast，不重复） */
const showNoResult = computed(
  () =>
    meta.searchSettled &&
    !meta.multiSearching &&
    !meta.searchFailed[meta.manualSearchSource] &&
    activeCandidates.value.length === 0,
)

// ===== 批量操作（用户 2026-11-23）=====
// 「只有批量操作游戏库时才弹出操作栏」：平时卡片上没有任何按钮，
// 点顶栏的「批量操作」才进入选卡模式，操作栏展开在刷新按钮所在的那张卡里。
/** 是否在批量模式：进入后点卡片 = 选中 / 取消选中，不再进详情 */
const batchMode = ref(false)
/** 已选中的卡片 key（`source:workId`，来源不同的同编号是两条记录） */
const selectedKeys = ref<string[]>([])

// ===== 批量操作长条的定位（2026-12-13 重做）=====
//
// 用户报的问题：「批量操作的弹出框在窗口不同大小可能被遮挡 修改 同时css样式改为胶囊形状」。
// 原因很直白：原来写死 fixed + right:15px —— 那 15px 是**相对视口**的，
// 而内容区是 max-w-5xl 居中的，窗口一缩窄、外侧留白没了，长条就直接压在卡片上；
// 而且它没有 top，纵向走的是"静态位置"，窗口矮的时候会跟标题栏/底边抢地方。
//
// 现在的算法（进入批量模式、窗口缩放、内容宽度变化时各重算一次）：
//   · 外侧留白够（≥ 间距 8 + 条宽 56 + 离窗口边的呼吸位 12）→
//     整条贴在内容区右边缘之外，只占那条本来空着的留白，网格一个像素都不动；
//   · 外侧留白不够（窄窗口 / 侧栏展开挤窄）→ 长条收到离窗口右边 12px。
//     ⚠️ 这里**不让网格让位**（2026-12-13 用户「批量操作的胶囊出现时 也会导致
//     cover 排布轻微变化 修改」）：让位会让 auto-fill 网格的可用宽度变小，
//     列数与每列宽度都会跳一下，封面肉眼可见地重排。宁可让这颗 56px 的小胶囊
//     半透明压在最后一列卡片右角上，也不要整片封面跳排版。
//   · 纵向居中（top:50% + translateY），不再依赖静态位置 —— 这是"被遮挡"的另一半原因。
//
// 用 fixed 而不是 absolute：长条要一直可见，页面滚动时不该跟着卡片滚走。
const gridRowEl = ref<HTMLElement | null>(null)

/** 长条宽 / 与内容区的间距 / 与窗口边的最小呼吸位（px），与下面 CSS 里的宽度必须一致 */
const BATCH_PANEL_WIDTH = 56
const BATCH_PANEL_GAP = 8
const BATCH_PANEL_MIN_EDGE = 12

/** 长条右边缘离视口右边的距离（px） */
const batchPanelRight = ref(BATCH_PANEL_MIN_EDGE)

/** 长条上边缘离视口顶部的距离（px）；0 = 还没测到，此时保持 CSS 里的居中兜底 */
const batchPanelTop = ref(0)

/** 长条元素本身：测 offsetHeight 用（要按真实高度算纵向居中） */
const batchPanelEl = ref<HTMLElement | null>(null)

/**
 * 测量并写入长条的 right。
 *
 * 为什么用 getBoundingClientRect 而不是量 scrollWidth：内容区本身是居中的，
 * 只有视口坐标才知道"它右边还剩多少"，而这个数会随侧栏折叠/展开、窗口缩放一起变。
 *
 * ⚠️ 2026-12-13 用户报「批量操作的胶囊出现时 也会导致 cover 排布轻微变化 修改」——
 * 之前这里会在窄窗口时给网格加一条 padding-right「让位」，那一下让网格实际内容宽
 * 少了几十像素，auto-fill 的列数/每列宽度就变了，肉眼能看出封面轻微重排。
 * 现在**彻底不给网格让位**（网格宽度在任何窗口尺寸下都与批量模式无关）：
 * 外侧留白够就把长条放到内容区右侧之外；不够就收到离窗口右边 12px，
 * 由下面的 .lib-batch-panel 自己半透明浮在卡片上方 —— 按钮是固定 56px 宽的小胶囊，
 * 窄窗口下压住最后一列卡片右角的观感，远好过整片封面跳一下排版。
 */
function measureBatchPanel() {
  const row = gridRowEl.value
  if (!row) return
  const rect = row.getBoundingClientRect()
  const outerSpace = window.innerWidth - rect.right
  // 整条放到内容区右侧需要：间距 + 条宽 + 右边最小呼吸位
  const needed = BATCH_PANEL_GAP + BATCH_PANEL_WIDTH + BATCH_PANEL_MIN_EDGE
  batchPanelRight.value = outerSpace >= needed
    ? outerSpace - BATCH_PANEL_GAP - BATCH_PANEL_WIDTH
    : BATCH_PANEL_MIN_EDGE
  measureBatchPanelTop()
}

/**
 * 长条纵向位置（2026-12-14 新增）。
 *
 * 原来写死 top:50% + translateY(-50%)，是**相对整个视口**居中。
 * 但内容区上方还有标题栏（30px）与 hero（260px），页面顶部那一行「退出批量」
 * 按钮就在 y≈341 的地方 —— 视口 700 高时长条正好落在 250~449，
 * 于是一进批量模式，胶囊就把「退出批量」按钮压掉了（实测 600~1150px 全部命中）。
 *
 * 现在改成在**网格区域**里居中：上界取网格顶部（= 标题卡片下沿），
 * 下界取视口底部。这样长条永远不会盖住标题卡片里的任何按钮，
 * 也不会因为窗口很矮而跑到网格上方去。网格还没测量到之前（第一帧）先不动。
 */
function measureBatchPanelTop() {
  const row = gridRowEl.value
  if (!row) return
  const rect = row.getBoundingClientRect()
  const top = Math.max(rect.top, 0)
  const bottom = window.innerHeight
  // 可用高度不够整条时，贴着上界放（优先保证不压标题栏按钮）
  const space = bottom - top
  const panelH = batchPanelEl.value?.offsetHeight ?? 0
  batchPanelTop.value = panelH > 0 && space > panelH
    ? Math.round(top + (space - panelH) / 2)
    : Math.round(top + 8)
}

/** 长条的内联样式：right 与 top 都由上面的测量算出来 */
const batchPanelStyle = computed(() => ({
  right: `${batchPanelRight.value}px`,
  top: `${batchPanelTop.value}px`,
}))

/**
 * 盯住网格那一行的尺寸变化（侧栏折叠/展开只改内容区宽度、不改窗口尺寸，
 * 单靠 window.resize 会漏掉这种变化）。
 */
let batchPanelObserver: ResizeObserver | null = null

/**
 * 当前选中的库记录（删除时交给 store）。
 *
 * **按 visibleWorks 过滤**（2026-12-14 改，原来是 library.works）：
 * 批量模式与筛选是叠加的 —— 用户开了筛选、进了批量模式，屏幕上只看到 5 张，
 * 这时"全选"如果选的是库里全部 40 张，一删就是 40 张。任何涉及"用户看得到什么"的
 * 操作都必须以 visibleWorks 为准。同时它天然保证刷新后不会带上已不存在的 key。
 */
const selectedWorks = computed(() =>
  visibleWorks.value.filter((item) => selectedKeys.value.includes(itemKey(item))),
)
const selectedCount = computed(() => selectedWorks.value.length)

/**
 * 当前可见的列表是否已经全选（空列表不算全选）。
 *
 * 口径是"可见项"而不是"全库"：与 selectedWorks 一致，
 * 否则筛出 5 张、库里 40 张时，全选按钮永远显示"未全选"（选了 5 也还是 5/40）。
 */
const allSelected = computed(
  () => visibleWorks.value.length > 0 && selectedWorks.value.length === visibleWorks.value.length,
)

function isSelected(item: Pick<LibraryWork, 'source' | 'workId'>): boolean {
  return selectedKeys.value.includes(itemKey(item))
}

/** 进入批量模式：清空上次的选择，并测量一次「右侧还有没有地方放宽条」 */
function enterBatch() {
  batchMode.value = true
  selectedKeys.value = []
  // 进批量模式的同一帧就要知道该不该给网格让出右侧留白，否则第一帧会长条压住卡片。
  // ⚠️ 纵向位置要等长条**渲染出来**才能量到 offsetHeight，所以第二帧再补一次：
  //    第一帧拿到 right（网格位置已知），第二帧按真实高度算 top。
  void nextTick(() => {
    measureBatchPanel()
    void nextTick(measureBatchPanelTop)
  })
}

/** 退出批量模式：卡片恢复成"点开详情" */
function exitBatch() {
  batchMode.value = false
  selectedKeys.value = []
  void nextTick(measureBatchPanel)
}

function toggleSelect(item: LibraryWork) {
  const key = itemKey(item)
  selectedKeys.value = selectedKeys.value.includes(key)
    ? selectedKeys.value.filter((k) => k !== key)
    : [...selectedKeys.value, key]
}

/**
 * 全选 / 取消全选：只作用在**当前可见**的作品上（与 selectedWorks 同口径）。
 *
 * 不做"条件变了就自动清空选中"那套：用户的典型流程是"筛一批 → 全选 → 删除"，
 * 中途改条件再改回来很常见，清空会让他白选一遍。代价是条件变化后可能残留
 * 一些已不可见的选中项 —— 但那不影响安全，因为 selectedWorks 会**过滤掉**它们，
 * 删除时永远只删看得见的那些。避免的正是"悄悄多删"。
 */
function toggleSelectAll() {
  selectedKeys.value = allSelected.value ? [] : visibleWorks.value.map((item) => itemKey(item))
}

/**
 * 点击水纹：从指针落点扩散一个圆再淡出（用户 2026-11-25 要求「cover 添加点击水纹扩散动画」）。
 * 为什么用命令式 DOM 而不是 v-for 状态数组：水纹是一次性的装饰，动画结束即销毁；
 * 放进响应式状态会让整张网格跟着重渲染，而卡片本身不需要知道有几个水纹。
 * 圆用「卡片对角线 × 2」当直径，保证从任意落点扩散都能盖满整张封面。
 */
function spawnRipple(card: HTMLElement, event: MouseEvent) {
  const rect = card.getBoundingClientRect()
  const size = Math.hypot(rect.width, rect.height) * 2
  const ripple = document.createElement('span')
  ripple.className = 'lib-ripple'
  ripple.style.width = `${size}px`
  ripple.style.height = `${size}px`
  ripple.style.left = `${event.clientX - rect.left}px`
  ripple.style.top = `${event.clientY - rect.top}px`
  card.appendChild(ripple)
  // animationend 为主（动画放完立刻收）；再挂一个兜底定时器：
  // 窗口被遮挡/动画被节流时 animationend 可能迟迟不来，不能把水纹节点留在 DOM 里。
  ripple.addEventListener('animationend', () => ripple.remove(), { once: true })
  window.setTimeout(() => ripple.remove(), 1100)
}

/** 点卡片：批量模式下只切换选中；平时进作品详情。两种情况都先扩散一圈水纹。 */
function handleCardClick(item: LibraryWork, event: MouseEvent) {
  const card = event.currentTarget as HTMLElement | null
  if (card) spawnRipple(card, event)
  if (batchMode.value) {
    toggleSelect(item)
    return
  }
  void openWork(item)
}

// ===== 封面右键菜单（2026-12-10）=====
//
// 用户原话：「cover 添加定位 naive ui 下拉菜单 选项包括开始游戏 游戏状态调整」，
// 问清后的口径：
//   · 定位方式 = **鼠标右键在 cover 区域时出现下拉菜单**（不是常驻的「⋯」按钮）；
//   · 「右键弹菜单；左键保持现状（进作品详情）」—— 所以下面是 contextmenu 事件，
//     完全没有动 handleCardClick；
//   · 批量模式下右键不弹（那时左右键都该只表示"选中"，弹一个能删库的菜单会出事）。
//
// 状态放在页面而不是菜单组件里：菜单需要"弹在哪、指向谁"，这是页面才知道的信息；
// 菜单组件只负责"显示三个动作 + 干活"。
const ctxMenu = ref<{
  show: boolean
  work: LibraryWork | null
  x: number
  y: number
}>({ show: false, work: null, x: 0, y: 0 })

/**
 * 右键一张封面：拦掉系统菜单，把指针位置记下来当浮层坐标。
 *
 * 坐标用 clientX/clientY（视口坐标）而不是 pageX/pageY：
 * n-dropdown 的 x/y 是按视口定位的，页面滚动后 pageY 会带着 scrollTop 偏移，
 * 菜单就会弹到别的位置去。
 */
function handleCardContextMenu(item: LibraryWork, event: MouseEvent) {
  event.preventDefault()
  if (batchMode.value) return
  ctxMenu.value = { show: true, work: item, x: event.clientX, y: event.clientY }
}

/**
 * 菜单里干完活（启动过 / 改了状态 / 删掉了）后让页面跟上。
 *
 * 为什么不是所有动作都 refresh 整个列表：启动只写 last_launch_at（队列排序要用，
 * 必须重读）；改状态在菜单组件里已经就地改了那条记录；删除由 store 自己从列表里摘掉。
 * 这里统一重读一次最省心 —— 库里就几十条，一次 list + 封面是本地 IPC，秒回。
 */
async function handleContextChanged() {
  await library.refresh()
}

/** 删除所选：确认由 n-popconfirm 气泡承担。
 *  删除是游戏库的「移除」，耗时与条数相关（逐条删库记录 + 封面文件）。
 *  2026-11-25 用户收紧 toast 口径后，进行中不再弹 loading 提示 ——
 *  删除按钮自己会转圈（:loading="library.removing"）；结束后只留一条结果提示。 */
async function handleBatchDelete() {
  if (!selectedCount.value || library.removing) return

  let removed = 0
  try {
    removed = await library.removeMany(selectedWorks.value)
  } catch (e) {
    // removeMany 自己会兜住逐条失败；走到这里说明是意外错误（此时选择集留着，方便重试）
    toastError('删除失败', { description: e instanceof Error ? e.message : '请稍后再试' })
    return
  }
  selectedKeys.value = []

  if (removed > 0) {
    toastSuccess(removed > 1 ? `已移除 ${removed} 款游戏` : '已移除 1 款游戏', {
      description: '封面文件也一并删除了',
    })
    // 部分失败时 libraryStore 已弹「有游戏没能删除」的 toast，这里不再重复
  }

  // 全删光了就没有"选卡"的意义了，自动退回普通浏览。
  // 判据是 **visibleWorks**（不是 library.works）：开着筛选时删完可见的那几张，
  // 库里可能还剩被筛掉的，但当前视图已经一张都没有了 —— 继续留在批量模式下
  // 用户会盯着空网格无从下手。
  if (removed > 0 && !visibleWorks.value.length) exitBatch()
}

/**
 * 打开「添加游戏」弹窗：清掉上一次的搜索结果/错误/状态，并清空输入框。
 * mode=manual 时默认 DLsite；mode=scan 时沿用下拉菜单刚设置的扫描来源。
 * 扫描结果保留（scanStore 独立于弹窗），重新打开还能接着点上次扫到的名字。
 */
function openAddGame(mode: AddMode = 'manual') {
  meta.clearResult()
  meta.keyword = ''
  meta.setManualSearchSource('dlsite')
  meta.clearResult()
  addMode.value = mode
  searchOpen.value = true
}

/**
 * 提交搜索：**DLsite 与 Steam 一起搜**（metaStore.runMultiSearch）。
 * 命中作品（按编号精准抓）就直接进作品库；只是候选列表就留在弹窗里让用户点「详情」。
 *
 * ⚠️ 必须用 `runMultiSearch()` 的返回值把关，不能只看 `meta.work`：
 * store 里可能还留着上一次搜索的作品，搜索栏为空时点「搜索」会拿它跳详情页
 * （用户报的 bug）。空关键词时只提示「搜索栏不能为空」并返回 false。
 *
 * 2026-11-28 起关键词搜索是**流式的**（谁先返回先显示谁）：候选两路各回各写，
 * 但 `runMultiSearch()` 仍要等两路都结束才 resolve，所以命中作品的跳转照旧在这里判断。
 */
async function submitSearch() {
  const searched = await meta.runMultiSearch()
  if (!searched) return
  if (meta.work) finishSearch()
}

/**
 * 点扫描结果里的「详情」：按编号精确抓取后进 /works 核对。
 * Steam 条目按 appid 读商店详情（source='steam'），其余仍走 DLsite 缓存优先。
 * 写库不在这里 —— 是否入库由 ScanPanel 的「全部入库 / 入库所选」决定。
 */
async function openScanResult(workId: string, source: LibrarySource = 'dlsite') {
  await meta.loadById(workId, false, source)
  if (meta.work) finishSearch()
}

/** 点候选「详情」：按当前选中的来源精确抓取 → 进作品库（新增来源无需改这里） */
async function chooseCandidate(id: string) {
  await meta.loadById(id, false, meta.manualSearchSource)
  if (meta.work) finishSearch()
}

/** 搜索成功：清空输入框 + 关弹窗 + 进作品库看详情（关键词不留到下一次开窗） */
function finishSearch() {
  meta.keyword = ''
  searchOpen.value = false
  void router.push('/works')
}

/**
 * 点封面进入作品库详情：
 * **先把作品取回来、再切路由**（用户 2026-11-27：打开作品页会短暂闪「游戏库还是空的」）。
 * 反过来的话 /works 会先挂载一帧「还没有选中作品」的空状态：store 里还没有 work，
 * 缓存读取也至少要走一次 IPC。取不到作品就留在游戏库（错误已由 store 弹 toast）。
 * 必须把卡片的来源一并带过去：同一个编号在 dlsite / steam 里是两条记录。
 */
async function openWork(item: LibraryWork) {
  await meta.loadById(item.workId, false, item.source as LibrarySource)
  if (meta.work) await router.push('/works')
}

/**
 * 拖入 exe 文件（2026-12-17 用户第 4 条）：
 * 只接受 .exe；文件名去扩展名并把 `_` `.` 换成空格作搜索词（scanStore.loadDroppedExes）。
 * 流程复用扫描多源：打开添加游戏弹窗（扫描模式）→ 选主数据源/查询源 → 多源匹配 → 入库时记录 exe 路径。
 */
function handleFilesDropped(event: { data?: { files?: string[] } }) {
  const files = Array.isArray(event?.data?.files) ? event.data.files : []
  const exes = files.filter((file) => /\.exe$/i.test(file))
  if (!exes.length) {
    toastError('只支持拖入 .exe 文件')
    return
  }
  if (exes.length !== files.length) {
    toastError(`已忽略 ${files.length - exes.length} 个非 exe 文件`)
  }
  scan.setSource('folder')
  scan.loadDroppedExes(exes)
  openAddGame('scan')
}

let offFilesDropped: (() => void) | null = null

onMounted(() => {
  // 每次进页面都重新读一次：别的页面刚抓完的作品要能立刻看到
  void library.load(true)
  // 文件拖放事件（main.go 里 EnableFileDrop + OnWindowEvent 转发）
  offFilesDropped = Events.On('files-dropped', handleFilesDropped)
  // 长条位置依赖"内容区右边缘到窗口右边还剩多少"，窗口尺寸与内容宽度一变就要重算：
  // 窗口缩放走 resize，侧栏折叠/展开改的是内容区宽度（窗口尺寸不变），所以还要一个
  // ResizeObserver 盯住网格那一行 —— 两条一起挂，才不会出现"侧栏一收长条就被遮"。
  window.addEventListener('resize', measureBatchPanel)
  if (typeof ResizeObserver !== 'undefined') {
    batchPanelObserver = new ResizeObserver(() => measureBatchPanel())
    if (gridRowEl.value) batchPanelObserver.observe(gridRowEl.value)
  }
  measureBatchPanel()
})

onUnmounted(() => {
  window.removeEventListener('resize', measureBatchPanel)
  batchPanelObserver?.disconnect()
  batchPanelObserver = null
  offFilesDropped?.()
  offFilesDropped = null
})
</script>

<style scoped>
/* ===== 页面内容宽度（2026-12-14 改）=====
   原来是模板里的 `max-w-5xl`（= 1024px）钉死。问题不是"居中不好看"，而是
   **大窗口下白放着空间不用**：1600px 窗口里内容区 1024，左右各空 324/252；
   1920px 里空 484/412。封面网格因此永远是 5 列 × 181px，窗口再宽也不变 ——
   用户本次要求「让内容随着窗口大小变化而变化」。

   改成 1280px（80rem）上限：
   · 1600 / 1920 → 都是 7 列 × 163px（比原来 5 列 × 181px 每行多放两张）；
   · 1200 → 6 列；1000 → 5 列；900 → 4 列；600 → 2 列。
   没做成"完全铺满"：1920 会变成 11 列 × 152px，一行 11 张竖版封面太碎，
   而且与 /stats（6xl）、/todo（3xl）的居中口径差得更远。

   ⚠️ max-width 必须写在页面自己的类上、而不是模板里：外层 router-view 会把
   `flex-1 min-w-0 ... bg-primary p-6` 这些类**合并到页面根元素**上，
   模板里再写 `max-w-*` 是拼在同一批工具类里，改断点时会跟外层那串混在一起难分辨。 */
.lib-page {
  max-width: 1280px;
}

/* ===== 内容区的容器查询宿主（2026-12-14）=====
   用户本次要求「让内容随着窗口大小变化而变化」，所以 hero 这类固定像素的东西
   也要跟着内容区宽度走。断点用**容器查询**而不是 @media —— 项目既有规则
   （见 SilverRoom 项目记忆）：本机 dpr=1.25，@media 量的是视口，
   窗口"看起来还很宽"时就已经塌了；而且侧栏折叠 72 ↔ 展开 250 会改内容区宽度 178px，
   @media 完全看不见。容器查询量的就是这一列的真实宽度，三种变化同一条判据。

   ⚠️ container-type 会造出 containing block —— 实测**不影响**里面那颗
   `position: fixed` 的批量胶囊（它仍然贴视口右边，坐标完全不变），
   因为 fixed 的包含块只被 transform / filter / will-change / contain:paint 打断，
   而 inline-size 的尺寸遏制不属于这几类。 */
.lib-body {
  container-type: inline-size;
  container-name: lib-body;
}

/* ===== 加载骨架屏（2026-11-27 用户要求：数据加载中用 naive 的 Skeleton）=====
   与真实封面同比例（2:3）、同约宽，加载完成后卡片在原地替换它，不跳布局。 */
.lib-skeleton {
  width: 100%;
  aspect-ratio: 2 / 3;
  /* 2026-12-19 用户：library 封面与 work 界面封面同圆角（16px） */
  border-radius: 16px;
  overflow: hidden;
}

.lib-skeleton :deep(.n-skeleton) {
  height: 100%;
  border-radius: inherit;
}

/* ===== 封面卡片（仿 Steam 库卡片，2026-11-25；hover 效果 2026-12-14 换成参考 CSS）=====
   · hover：上浮 3px + 放大 1.05 + 透视后仰 rotateX(15deg) + 阴影加深
           + 封面轻微放大 + 一道高光斜扫 + 底部名称浮层淡入；
   · 点击：从指针落点扩散一圈水纹（.lib-ripple）；
   · 批量模式：未选中压暗去饱和、左上角常驻方形勾选框（见 .lib-batch-mode）。
   位移只用 transform，不参与网格布局 —— 相邻卡片不会被挤走。

   transform-origin: center top（参考 CSS 原值）：倾斜时**上沿钉住、下沿向外倒**，
   卡片只朝观察者展开、不会整体往上窜；如果沿用默认的 center，rotateX 会让卡片
   下半截往外甩、上半截往后退，密集网格里看着像整块在滑动。
   transform-style: preserve-3d 一并带上（与参考一致）；注意 overflow: hidden 存在时
   浏览器会把 preserve-3d 降级成 flat，这里不影响观感，留着是为了将来去掉 overflow 时不返工。
   半透明色一律 color-mix（UnoCSS 规则是精确匹配，不能写 bg-secondary/50）。 */
.lib-card {
  /* 2026-12-19 用户：「library界面cover与work界面cover同圆角数值 变为圆角」：
     与 .work-hero-cover 同值 16px（覆盖此前 library 卡片容器的方角口径）。 */
  border-radius: 16px;
  border: 1px solid var(--color-border);
  box-shadow: var(--color-shadow);
  transform-origin: center;
  transform: translateZ(0);
  transition:
    border-color var(--motion-fast) var(--ease-enter),
    box-shadow var(--motion-base) var(--ease-enter),
    transform var(--motion-base) var(--ease-enter),
    opacity var(--motion-fast) var(--ease-enter),
    filter var(--motion-fast) var(--ease-enter);
}

.lib-card:hover {
  z-index: 2;
  /* 2026-12-19 改参考风格：去掉 3D 后仰，改为干净的上浮 + 轻微放大 */
  transform: translateY(-4px) scale(1.03);
  box-shadow: var(--color-shadow-heavy);
}

/* 高光斜扫（参考 CSS 的 .card:after）：一条 200% 宽的白色斜带，平时停在卡片右上角外、
   只留 10% 的一层薄反光；hover 时变大角度（45°→25°）并往上掠过，亮度提到 15%。
   位置只用 top/transform，width 溢出部分由 .lib-card 的 overflow: hidden 裁掉。
   z-index 2：压在封面之上、名称浮层（3）与勾选框（4）之下，不会盖住任何交互元素。 */
.lib-card::after {
  content: '';
  position: absolute;
  top: -90%;
  left: -20px;
  z-index: 2;
  width: 200%;
  height: 100%;
  background: linear-gradient(
    to top,
    transparent,
    color-mix(in srgb, var(--color-text-on-image) 100%, transparent) 15%,
    color-mix(in srgb, var(--color-text-on-image) 50%, transparent)
  );
  opacity: 0.1;
  transform: rotate(45deg);
  pointer-events: none;
  transition:
    transform var(--motion-base) var(--ease-enter),
    top var(--motion-base) var(--ease-enter),
    opacity var(--motion-base) var(--ease-enter);
}

.lib-card:hover::after {
  top: -40%;
  opacity: 0.15;
  transform: rotate(25deg);
}

/* 封面图**不再单独放大**：参考 CSS 的缩放是做在卡片上的（scale 1.05），
   图跟着卡片一起放大；再叠一层内部缩放会变成 1.05 × 1.045 ≈ 1.1 的两段放大，
   边缘会明显发虚、也和参考不一致。要恢复内部微放大，把下面这条 scale 放回去即可。 */
.lib-card-img {
  transition: transform var(--motion-base) var(--ease-enter);
}

.lib-card:hover .lib-card-img {
  transform: scale(1.04);
}

/* 名称浮层：平时在封面下沿外、透明，hover / 键盘聚焦时淡入。
   图片上压白字 → 用图片专用 token（两套主题都是白字 + 黑色渐变）。 */
.lib-card-caption {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 3;
  padding: 22px 8px 7px;
  overflow: hidden;
  font-size: 11px;
  line-height: 1.35;
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-on-image);
  background: linear-gradient(
    to top,
    color-mix(in srgb, var(--color-hero-veil) 92%, transparent),
    transparent
  );
  opacity: 0;
  transform: translateY(8px);
  pointer-events: none;
  transition:
    opacity var(--motion-base) var(--ease-enter),
    transform var(--motion-base) var(--ease-enter);
}

.lib-card:hover .lib-card-caption,
.lib-card:focus-visible .lib-card-caption {
  opacity: 1;
  transform: translateY(0);
}

/* 点击水纹：位置由 JS 写在 left/top（相对卡片），直径 = 卡片对角线 × 2。 */
.lib-ripple {
  position: absolute;
  z-index: 5;
  border-radius: 50%;
  background: radial-gradient(
    circle,
    color-mix(in srgb, var(--color-text-on-image) 46%, transparent) 0%,
    color-mix(in srgb, var(--color-text-on-image) 18%, transparent) 45%,
    transparent 70%
  );
  transform: translate(-50%, -50%) scale(0);
  pointer-events: none;
  animation: lib-ripple-spread 800ms var(--ease-enter) forwards;
}

@keyframes lib-ripple-spread {
  from {
    transform: translate(-50%, -50%) scale(0);
    opacity: 0.9;
  }
  to {
    transform: translate(-50%, -50%) scale(1);
    opacity: 0;
  }
}

/* ===== 批量模式 =====
   卡片样式变化本身就是「现在点封面是选择」的提示：
   未选中的压暗 + 去饱和，hover 恢复；左上角常驻方形勾选框（选中填品牌色）。 */
.lib-batch-mode .lib-card:not(.lib-selected) {
  opacity: 0.6;
  filter: saturate(0.55);
}

.lib-batch-mode .lib-card:not(.lib-selected):hover {
  opacity: 1;
  filter: none;
}

/* 选卡时不上浮、不倾斜、不扫高光：避免点错，也避免高光盖住勾选框 */
.lib-batch-mode .lib-card:hover {
  transform: none;
}

.lib-batch-mode .lib-card::after {
  display: none;
}

.lib-batch-mode .lib-card-caption {
  display: none;
}

.lib-check {
  position: absolute;
  top: 8px;
  left: 8px;
  z-index: 4;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border: 1px solid color-mix(in srgb, var(--color-text-on-image) 70%, transparent);
  border-radius: 4px;
  background: color-mix(in srgb, var(--color-hero-veil) 55%, transparent);
  color: var(--color-text-on-image);
  transition:
    background var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter);
}

.lib-check--on {
  border-color: var(--color-primary);
  background: var(--color-primary);
  color: var(--color-text-on-brand);
}

.lib-selected {
  border: 2px solid var(--color-primary);
}

/* 选中遮罩：铺满封面，品牌色半透明；勾选图标用反色文字（浅色品牌配米白、深色品牌配深绿）。
   z-index 3：必须高于高光斜扫（::after z-index 2），否则选中时那道白边会浮在品牌色遮罩之上。 */
.lib-select-mask {
  position: absolute;
  inset: 0;
  z-index: 3;
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in srgb, var(--color-primary) 38%, transparent);
  color: var(--color-text-on-brand);
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-fast) var(--ease-enter);
}

.lib-selected .lib-select-mask {
  opacity: 1;
}

/* ===== 右侧批量操作长条（批量模式下浮出的独立小卡片，胶囊形）=====
   用户 2026-11-23 要求：「在游戏库字样下方游戏卡片右侧显示 并且使用长条浮空设计
   作为独立卡片弹出」「不遮盖现有ui」「不挤压现有ui」「太宽了 遮挡住了ui」；
   2026-12-13 又要求「批量操作的弹出框在窗口不同大小可能被遮挡 修改 同时css样式改为胶囊形状」。

   定位（两个方向的算法都在 script 里，见 measureBatchPanel / measureBatchPanelTop）：
     · 横向 right 由 JS 算 —— 外侧留白够就整条贴到内容区右边缘之外（只用那条本来空着的
       留白，谁也碰不到）；不够就收到离窗口右边 12px（宁可轻微压住最后一列卡片的右角，
       也不能被窗口裁掉）。这就是「窗口不同大小被遮挡」的修法：不再写死 right:15px。
     · 纵向 top 由 JS 算 —— 在**网格区域**（标题卡片下沿 → 视口底部）里居中，
       而不是相对整个视口居中（2026-12-14 改）。旧写法 top:50% + translateY(-50%)
       会让长条落到 y≈250~450，正好压住标题卡片里那颗「退出批量」按钮（实测 600~1150px 全命中）。
     · fixed 而不是 absolute：页面滚动时它要一直停在视野里（长条是操作栏，
       不该跟着卡片滚出屏幕）。宽 56px，**不参与网格布局**，网格宽度一个像素都不变。

   胶囊形（用户 2026-12-13「css样式改为胶囊形状」）：border-radius 取宽度的一半 999px，
   两端自然成半圆；内边距上下留够，首尾两个图标才不会顶到圆弧上。
   z-index 1050：低于标题栏（1100）、高于侧栏（1000）与页面内容。 */
.lib-batch-panel {
  position: fixed;
  /* 纵向位置由 measureBatchPanelTop() 按「网格区域」算出来写进内联 top。
     ⚠️ 这里**不能再写 translateY(-50%)**：内联 top 已经给的是上边缘坐标，
     再叠一条 -50% 的位移会把长条整体上移半个身高、跑到网格上方去。
     （2026-12-13 的写法是 top:50% + translateY(-50%)，两者是配套的；
       现在只保留了测量式定位，那条 transform 必须一起删掉。） */
  top: 50%;
  z-index: 1050;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  width: 56px;
  /* 上下比左右多留 8px：胶囊两端的半圆会"吃掉"视觉空间，内容要往中间收一点 */
  padding: 16px 0;
  border: 1px solid var(--color-border);
  border-radius: 999px;
  /* 2026-12-14：改成**半透明毛玻璃**。
     之前这里是 `background: var(--color-bg-card)`（完全不透明 #1f272f），
     可下面 measureBatchPanel 的注释一直写着"半透明压在卡片上方" —— 注释与实现不符。
     窄窗口（≤1150px）时胶囊必然会压住最后一列封面的右角 24-26px，实心色块压上去
     等于把那块封面挖掉一角；半透明 + 背景模糊则能透出下面的图，看得出"这是一层浮在上面的工具"。
     72% 是不压死内容、又保证胶囊内图标与数字对比度足够的值（实测图标仍清晰可辨）。 */
  background: color-mix(in srgb, var(--color-bg-card) 72%, transparent);
  backdrop-filter: blur(14px) saturate(1.2);
  -webkit-backdrop-filter: blur(14px) saturate(1.2);
  box-shadow: var(--color-shadow-heavy);
}

.lib-batch-count {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1px;
  margin: 0;
  line-height: 1.1;
  font-variant-numeric: tabular-nums;
}

.lib-batch-num {
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text-primary);
}

.lib-batch-total {
  font-size: 10px;
  color: var(--color-text-tertiary);
}

/* 操作竖向排布（用户要求）：一条竖线三个图标按钮 */
.lib-batch-actions {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}

/* 长条里的图标按钮沿用 naive 自己的口径（size=small + quaternary，28px），
   这里不额外覆盖尺寸 —— 它们与侧栏、标题栏的图标按钮同一套。 */
/* 出入场：从右侧滑入 + 淡入。
   ⚠️ 纵向位置由内联 top 决定（measureBatchPanelTop），元素自身不带 translateY，
   所以这里只写 translateX 即可，不会再像旧版那样需要把 -50% 一起带上。 */
.lib-drawer-enter-active,
.lib-drawer-leave-active {
  transition:
    opacity var(--motion-slow) var(--ease-enter),
    transform var(--motion-slow) var(--ease-enter);
}

.lib-drawer-enter-from,
.lib-drawer-leave-to {
  opacity: 0;
  transform: translateX(12px);
}

/* ===== 添加游戏弹窗（n-modal preset=card）=====
   目标：结果多时只让候选列表滚动、分页固定在卡片底部；弹窗整体不超过 86vh 且垂直居中，
   不必滚动整个窗口才能看到分页。 */

/* ===== 顶部工具条（2026-12-15 改版：仿参考 UI）=====
   胶囊搜索框 + 浅色底图标按钮 + 带图标与文字的「添加游戏」下拉按钮。
   搜索框与按钮都是 36px 高，整行垂直居中对齐。 */
.lib-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 2px 0;
}

.lib-search {
  flex: 1 1 auto;
  min-width: 160px;
  max-width: 560px;
}

.lib-search {
  border-radius: 999px !important;
  background: color-mix(in srgb, var(--color-bg-card) 62%, transparent) !important;
}

.lib-search :deep(.n-input__border),
.lib-search :deep(.n-input__state-border) {
  border-radius: 999px !important;
}

/* 数量小字：不换行、数字等宽 */
.lib-count {
  flex-shrink: 0;
  font-size: 12px;
  color: var(--color-text-tertiary);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

/* 右侧按钮组 */
.lib-toolbar-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

/* 筛选按钮有生效条件时：品牌色描边（用户要求「有筛选时按钮变成主题色描边」） */
.lib-filter-btn {
  position: relative;
}
.lib-filter-btn--on {
  color: var(--color-brand-text) !important;
}
.lib-filter-btn--on::after {
  content: '';
  position: absolute;
  inset: -2px;
  border: 1px solid var(--color-primary);
  border-radius: 10px;
  pointer-events: none;
}

/* 徽标容器：让 naive 的圆点压在按钮右上角而不把这一行撑高 */
.lib-filter-badge {
  display: inline-flex;
  align-items: center;
  line-height: 1;
}

/* 窄窗：隐藏添加游戏按钮的文字只留图标，避免工具条折成两行（容器查询块放最末尾） */
@container lib-body (max-width: 620px) {
  .lib-toolbar .lib-add-game-label {
    display: none;
  }
}
</style>

<!-- n-modal 会 teleport 到 body：这条规则必须非 scoped，否则不一定命中卡片根元素 -->
<style>
/* 添加游戏箭头：随菜单开合上下旋转（2026-12-17 用户第 1 条） */
.lib-add-game-arrow {
  transition: transform var(--motion-base) var(--ease-enter);
}
.lib-add-game-arrow--open {
  transform: rotate(180deg);
}

/* 拖入 exe 时 Wails runtime 给 data-file-drop-target 元素加 .file-drop-target-active */
.lib-page.file-drop-target-active::after {
  content: '松开以搜索 exe';
  position: fixed;
  left: 50%;
  top: 50%;
  transform: translate(-50%, -50%);
  padding: 14px 30px;
  border-radius: 999px;
  border: 1px dashed var(--color-primary);
  background: color-mix(in srgb, var(--color-primary) 16%, var(--color-bg-card));
  color: var(--color-brand-text);
  font-size: 15px;
  font-weight: 600;
  pointer-events: none;
  z-index: 50;
}

/* 手动搜索数据源下拉：固定 150px 宽 + 胶囊形触发框（与右侧搜索框同款，2026-12-17 用户第 5 条） */
.manual-source-select {
  width: 150px;
}
.manual-source-select .n-base-selection,
.manual-source-select .n-base-selection-label,
.manual-source-select .n-base-selection__border,
.manual-source-select .n-base-selection__state-border {
  border-radius: 999px !important;
}
.manual-source-option {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.add-game-modal {
  display: flex;
  flex-direction: column;
  max-height: 86vh;
  overflow: hidden;
}

.add-game-modal .n-card-header {
  flex-shrink: 0;
}

</style>
