<!-- frontend/src/views/StatsPage.vue
     数据分析页（/stats，2026-11-28 用户要求「数据分析需求 … 新建 router 界面」）。

     页面结构（全部来自本地 SQLite，不联网）：
       ① 顶部工具条  —— 区间选择 + 来源过滤 + 刷新（与其它 router 页同一套标题卡片）
       ② 总览数字    —— 总时长 / 游玩次数 / 活跃天数 / 玩过的作品 / 最长一次
       ③ 单日运行时长 —— 柱状图 / 热力图（后端已按区间补成连续日历）
       ④ 两张饼图并排 —— 时长占比（各作品） | 标签分布（2026-12-17 起饼图 / 词云可切换），与 ③ 同高
       ⑤ 下半区 split —— 左「时间运行分析」（时段 + 周几）| 右「最长游戏时长排名」

     2026-12-13 用户重新排布：「时长占比和标签分布 使用与单日运行时长一样大的新卡片
     排布在单日运行时长卡片下方 左右排布 下方是原来时间运行分析与时长游戏排名卡片」，
     所以 ④ 从原来嵌在 split 右栏里提出来了，下半区只剩两栏。同一天还要求
     「将stats界面的卡片改为圆角」（全站卡片是直角，这一页单独覆盖为 10px）。

     布局（2026-11-28 用户第二轮要求：「参考work的split 样式 用来排布不同卡片之间的大小
     参考naive ui 示例 且添加滚条 方便上下滚轮移动」）：
       · 整页是一个滚动容器（自己开滚 + scroll-fade 边缘渐隐），滚轮上下移动所有卡片；
       · 下半区用**横向 n-split** 切成「时间运行分析 / 最长游戏时长排名」两块，
         中间一条 1px 可拖的分割条（实现照搬 /works 的 WorksSplitBar 手感：
         静息透明、hover 亮品牌色、左右各 4px 透明热区）；
       · 上半区的工具条、单日卡片、两张饼图不参与 split —— 它们是"看数据的固定前提"，
         跟着滚轮走即可，让用户把可调的注意力留给下面那块内容区。

     UI 口径（按 2026-11-28 用户的「与其他 router ui 一起排布 ui css 样式统一」）：
       · 根容器 = w-full max-w-* mx-auto h-full min-h-0 flex flex-col（内容区自己开滚动）；
       · 卡片外壳一律 MetaSection（header 图标 + 标题 + 右侧动作）；
       · 加载态 n-skeleton、空态在加载完成后才出现、出错显示本块文案；
       · 不手写图表 SVG —— 图表统一走 components/stats/StatsChart（封装 vue-echarts）。

     数据口径要在界面上说清楚（不然用户会觉得数字对不上）：
       · 时长来自日桶（含 2026-11-28 之前的老数据）；
       · 次数 / 时段分布来自 2026-11-28 起才记录的游戏会话（启动到退出为一段）；
       · 所以老日期"有时长没次数"是正常的 —— 工具条下方有一行小字说明断层从哪天开始。

     零值口径（用户 2026-12-05「考虑时长为零和hour为零的情况 全为零显示暂时没有游玩记录
     hour为零只显示min」）：时长格（总时长 / 最长一次）全零时说人话、hour 为 0 时只画 min；
     还有"秒数 > 0 但不足 1 分钟"这第三种零 → 「不到 1 分」。
     三段逻辑都写在下面 EMPTY_PLAY_TEXT / splitHoursMinutes 那一段注释里。
-->
<template>
  <!-- 2026-12-17 用户「stats 相关 css 统一 library 界面」：整页滚动容器照搬 library 的
       `v-scroll-fade + scroll-fade + overflow-y-auto + scrollbar-theme`（不再用 n-scrollbar），
       页面宽度上限也统一成 1280px。 -->
  <div
    v-scroll-fade
    class="stats-page scroll-fade w-full mx-auto h-full min-h-0 overflow-y-auto scrollbar-theme select-text"
  >
    <div class="stats-body flex flex-col gap-4 pb-2 pr-2">
        <!-- ① 工具条：标题 + 区间（块状三档 + 全部 + 自定义日历）+ 来源过滤 + 刷新 -->
        <MetaSection icon="i-lucide-chart-column" title="游玩统计" class="stats-toolbar-card">
        <template #actions>
          <!-- 区间选择（2026-12-10 用户要求「游玩选择日期统计改为 naive ui 选择器」，
               问清后定为：「第一个选项当前周 第二个当前月 第三个当前年 块状选择参考 todo
               的优先级选择样式 使用 naive ui」+「保留日历选择和全部」）。

               所以这里是一组 n-radio-group 块状按钮（与 todo 优先级同一个控件，
               naive 自带的分段单选，选中态是主题色块）：
                 本周 / 本月 / 今年 / 全部  —— 一键切到自然周期
                 再右边一个 n-date-picker，供"我要看某个任意区间"。
               三档自然周期的选中态由 store 的 rangeMode 决定（不是从日期反推：
               周一那天「本周」与「近 7 天」日期完全重合，反推会显示错的选中态）。 -->
          <SegmentedControl
            :model-value="stats.rangeMode === 'custom' ? null : stats.rangeMode"
            :options="RANGE_MODE_OPTIONS"
            aria-label="统计区间"
            :disabled="stats.loading"
            @update:model-value="onRangeModeChange"
          />

          <!-- 自定义区间：n-date-picker 的 range 模式（与 /works 编辑页同一套日历控件）。
               选完之后三档块会自动退出选中态（rangeMode → custom）。 -->
          <n-date-picker
            v-model:formatted-value="rangeValue"
            to="body"
            type="daterange"
            value-format="yyyy-MM-dd"
            size="large"
            clearable
            class="stats-range-picker w-[250px]"
            :disabled="stats.loading"
            @update:formatted-value="handleRangeChange"
          />

          <!-- 来源过滤：全部来源 / DLsite / Steam / VNDB（顺序取自 services/sources.ts 的 LIBRARY_SOURCES）。
               2026-12-17：选项前带本地打包的数据源图标 —— render-label 同时作用于「选中显示」与
               「下拉选项」，所以两处都会是 [图标 + 名称]；「全部来源」用 i-lucide-layers 占位保持对齐。 -->
          <n-select
            to="body"
            :value="stats.source"
            :options="sourceOptions"
            :render-label="renderSourceLabel"
            size="large"
            class="source-select stats-source-select w-[140px]"
            :disabled="stats.loading"
            @update:value="handleSourceChange"
          />

          <!-- 刷新：library 工具条同款浅底圆角按钮（2026-12-17 用户「控件统一大尺寸胶囊」） -->
          <n-tooltip trigger="hover">
            <template #trigger>
              <n-button
                :style="statsToolButtonStyle"
                :loading="stats.loading"
                :disabled="stats.loading"
                aria-label="刷新统计"
                @click="stats.load()"
              >
                <template #icon>
                  <span class="i-lucide-refresh-cw icon-sm" aria-hidden="true" />
                </template>
                <!-- 文字固定「刷新」：加载中只把图标换成转圈。以前切到「统计中…」会让按钮变宽、
                     整个工具条跟着抖一下（2026-12-17 用户报切换抖动，定位到就是这里）。 -->
                刷新
              </n-button>
            </template>
            {{ stats.loading ? '统计中…' : '刷新统计' }}
          </n-tooltip>
        </template>

        <!-- 总览数字：五格，窄窗口自动折行（n-grid 的 responsive）
             数字用 naive-ui NNumberAnimation 做动画（用户 2026-11-28「游玩统计数字使用naive ui的数值动画」）：
               · 次数 / 天数 / 作品数 = 一个整数动画 + 后缀；
               · 时长类（总时长 / 最长一次，2026-12-02 用户口径：
                 「总时间数(单位分钟)/60 = <num-h> h，mod 60 = <num-min> min，两个数字显示，
                   分别应用加载数字加载动画」）= **两个独立动画**：小时段与分钟段各一个
                 n-number-animation，谁跳谁的，不再是一个"12.3 小时"的合并数字。 -->
        <n-grid :cols="'1 480:2 900:5'" :x-gap="12" :y-gap="12">
          <n-gi v-for="stat in overviewCards" :key="stat.key">
            <div class="stat-cell">
              <div class="flex items-center gap-1.5">
                <span :class="stat.icon" class="icon-xs text-tertiary" aria-hidden="true" />
                <span class="text-[11px] text-tertiary truncate">{{ stat.label }}</span>
              </div>
              <!-- 加载中：数字位铺骨架（与真实数字同高，避免加载完跳一下） -->
              <n-skeleton v-if="stats.loading && !stats.loaded" text style="width: 70%; height: 26px" />
              <!-- 时长格全为 0（这段区间一次都没玩）：直接说人话，不画一个"0 h 0 min"，
                   也不画「—」（「—」是"没有这一项"，这里要表达"没有游玩记录"） -->
              <span v-else-if="stat.emptyText" class="stat-empty text-tertiary">{{ stat.emptyText }}</span>
              <!-- 无数据占位：次数 / 活跃天数 / 作品数为 0 时显示「—」不动画；
                   时长格为 0 且确实是"没玩过"时不走这里（上面那条先命中）。 -->
              <span v-else-if="stat.isDash" class="stat-value text-primary">—</span>
              <!-- 时长类：h 与 min 两个数字各自做一次数字动画（两个独立组件，各跳各的）。
                   哪一段为 0 就整段不画：hour 为 0 时只 display min（"37 min"），
                   min 为 0 时只 display h（"2 h"）—— 用户 2026-12-05「hour为零只显示min」，
                   反过来 0 min 同理（"2 h 0 min" 里的 0 是噪音）。 -->
              <span
                v-else-if="stat.split && (stat.split.hours > 0 || stat.split.minutes > 0)"
                class="stat-value text-primary stat-value--split"
              >
                <template v-if="stat.split.hours > 0">
                  <n-number-animation
                    :from="0"
                    :to="stat.split.hours"
                    :duration="800"
                    :active="stats.loaded && !stats.loading"
                  >
                    <template #default="{ value }">{{ Math.round(value) }}</template>
                  </n-number-animation>
                  <span class="stat-unit">h</span>
                </template>
                <template v-if="stat.split.minutes > 0">
                  <n-number-animation
                    class="stat-value--minutes"
                    :from="0"
                    :to="stat.split.minutes"
                    :duration="800"
                    :active="stats.loaded && !stats.loading"
                  >
                    <template #default="{ value }">{{ Math.round(value) }}</template>
                  </n-number-animation>
                  <span class="stat-unit">min</span>
                </template>
              </span>
              <!-- 第三种零：有记录但不足一分钟（秒数 > 0，却四舍五入到 0 min）——
                   两段都是 0 却说"没玩过"是错的，写 "0 min" 又像没记录，所以单独一句。 -->
              <span v-else-if="stat.subMinuteText" class="stat-value text-primary">{{ stat.subMinuteText }}</span>
              <!-- 其余格子：一个整数动画 + 后缀（NNumberAnimation 的默认插槽自定义格式化） -->
              <n-number-animation
                v-else
                class="stat-value text-primary"
                :from="0"
                :to="stat.animationValue"
                :duration="800"
                :active="stats.loaded && !stats.loading"
              >
                <template #default="{ value }">
                  {{ stat.format(value) }}
                </template>
              </n-number-animation>
              <span v-if="stat.hint" class="text-[11px] text-tertiary">{{ stat.hint }}</span>
            </div>
          </n-gi>
        </n-grid>

        <!-- 口径说明：只有在"存在只有日桶的老数据"时才出现，不打扰新用户 -->
        <p v-if="stats.legacyDayCount > 0" class="m-0 mt-3 text-[11px] text-tertiary leading-relaxed">
          <span class="i-lucide-info icon-xs text-tertiary align-middle" aria-hidden="true" />
          有 {{ stats.legacyDayCount }} 天的时长是早期记录（只有总时长、没有次数与时段）。
          {{ sessionsSinceText }}
        </p>
      </MetaSection>

      <!-- ② 单日运行时长：柱状图 -->
      <MetaSection icon="i-lucide-calendar-days" title="单日运行时长">
        <template #actions>
          <span v-if="daysSummary" class="text-xs text-tertiary whitespace-nowrap">{{ daysSummary }}</span>
          <!-- 柱状图 / 热力图切换（用户 2026-11-28「通过selector(在单日运行时长界面卡片内)
               可切换柱状图还是热力图 Heatmap naive ui」） -->
          <n-select
            to="body"
            :value="dayView"
            :options="dayViewOptions"
            size="small"
            class="w-[104px]"
            @update:value="setDayView"
          />
        </template>
        <!-- 出错：显示这一块的错误文案（不是骨架屏——骨架屏表示"还在加载"，会让人一直等） -->
        <p v-if="stats.daysError" class="m-0 py-8 text-center text-xs text-tertiary">{{ stats.daysError }}</p>
        <!-- 空态：加载完成后才出现；此时不画空图表（会显得"图挂了"） -->
        <p v-else-if="stats.loaded && !stats.days.length" class="m-0 py-8 text-center text-xs text-tertiary">
          这段时间还没有游玩记录。
        </p>
        <DayDurationChart v-else-if="dayView === 'bar'" :days="stats.days" :loading="stats.loading && !stats.loaded" />
        <DayHeatmapChart v-else :days="stats.days" />
      </MetaSection>

      <!-- ③ 两张饼图：标签分布 | 时长占比（2026-12-10 加的标签分布，2026-12-13 用户重新排布：
             「时长占比和标签分布 使用与单日运行时长一样大的新卡片 排布在单日运行时长卡片
              下方 左右排布 下方是原来时间运行分析与时长游戏排名卡片」，
             随后又定「把两张卡片换过来：时长占比改到右边」—— 所以现在是**左标签分布、右时长占比**）。

             所以它们不再是下半区 split 的一格，而是**紧贴在单日运行时长下面的一整行**，
             两张各占一半、高度与上面那张单日卡片完全一致。

             高度怎么做到"一样大"：不写死像素，而是**复用同一套结构** ——
             卡片外壳都是 MetaSection，body 里都是同一个高度的图表盒子
             （单日那张是 StatsChart 的 240px，这里用 .stats-pie-chart 的 240px）。
             卡片头一样高、内边距一样、图表区一样高，总高自然相等；
             写死一个 306px 之类反而会在换字体/换主题时错位。

             2026-12-13 追加要求：「时长占比 标签分布保持当前间隔但在中间添加 split」——
             两张卡片之间那条 16px 间距保留，只把「16px 的空隙」换成「一条 1px 可拖的分割条
             + 两侧各留同样的间距」。也就是包一层横向 n-split、给 pane 加 padding，
             视觉上的间隔仍是 16px，但中间那条能拖、能改两张卡的相对宽度。
             为什么不直接拿 grid 的 gap 当热区：1px 的线需要 ±4px 的热区（见 StatsSplitBar），
             16px 的 gap 两边各让 8px 就够，不必再借 gap。 -->
      <div ref="pieSplitEl" class="stats-pie-row">
        <n-split
          direction="horizontal"
          class="stats-pie-split"
          :size="pieSplitSize"
          :min="pieSplitMinStr"
          :max="pieSplitMaxStr"
          :resize-trigger-size="1"
          @update:size="onPieSplitSize"
        >
          <template #1>
            <div class="stats-pie-pane stats-pie-pane--left">
              <MetaSection icon="i-lucide-tags" title="标签分布" class="stats-pie-card">
                <template #actions>
                  <span v-if="tagSummary" class="text-xs text-tertiary whitespace-nowrap">{{ tagSummary }}</span>
                  <!-- 饼图 / 词云切换（2026-12-17 用户要求「保留现有标签分布饼图，新增词云视图，两者可切换」）：
                       两个互斥选项走项目统一的 SegmentedControl（滑块分段）；卡片头空间有限，用 medium。 -->
                  <SegmentedControl
                    :model-value="tagView"
                    :options="tagViewOptions"
                    aria-label="标签分布视图"
                    size="medium"
                    @update:model-value="setTagView"
                  />
                </template>
                <p v-if="stats.tagsError" class="m-0 text-xs text-tertiary">{{ stats.tagsError }}</p>
                <div v-else-if="stats.tagCounts.some((t) => t.works > 0)" class="stats-pie-chart">
                  <!-- 两种视图共用同一个 240px 盒子（.stats-pie-chart），切换时卡片高度不变、
                       与右侧「时长占比」保持等高。 -->
                  <TagSharePieChart
                    v-if="tagView === 'pie'"
                    :tags="stats.tagCounts"
                    :loading="stats.loading && !stats.loaded"
                  />
                  <TagWordCloud
                    v-else
                    :tags="stats.tagCounts"
                    :loading="stats.loading && !stats.loaded"
                  />
                </div>
                <!-- 空态要说清"为什么没有"：标签分布同时认抓取来的标签与用户手动整理过的标签
                     （2026-12-13 用户「去除这条限制」之后），所以这里什么都没画只可能是因为
                     这段时间玩的游戏没入库、或库里那几部确实没带任何标签。
                     不写清这一点用户会以为是统计坏了。 -->
                <div v-else-if="stats.loaded" class="stats-pie-empty">
                  <span class="i-lucide-tags icon-lg text-tertiary" aria-hidden="true" />
                  <p class="m-0 text-xs text-tertiary text-center leading-relaxed max-w-[42ch]">
                    这段时间还没有带标签的游玩记录。<br />
                    标签分布算的是玩过的作品自带的<b class="text-secondary font-medium">抓取标签</b>
                    加上你<b class="text-secondary font-medium">手动整理过</b>的标签。
                  </p>
                </div>
              </MetaSection>
            </div>
          </template>

          <template #resize-trigger>
            <StatsSplitBar direction="vertical" />
          </template>

          <template #2>
            <div class="stats-pie-pane stats-pie-pane--right">
              <MetaSection icon="i-lucide-pie-chart" title="时长占比" class="stats-pie-card">
                <template #actions>
                  <span class="text-xs text-tertiary whitespace-nowrap">前 {{ RANK_LIMIT }} 名</span>
                </template>
                <p v-if="stats.ranksError" class="m-0 text-xs text-tertiary">{{ stats.ranksError }}</p>
                <div v-else-if="stats.ranks.some((r) => r.seconds > 0)" class="stats-pie-chart">
                  <WorkSharePieChart :ranks="stats.ranks" :loading="stats.loading && !stats.loaded" />
                </div>
                <!-- 没有数据时不画空环图（只会让人以为加载失败），直接说一句 -->
                <p v-else class="stats-pie-empty">这段时间还没有游玩记录。</p>
              </MetaSection>
            </div>
          </template>
        </n-split>
      </div>

      <!-- ④ 下半区（用户 2026-11-28 定稿「左侧运行分析 右侧最长游戏时间排名」；
           2026-12-13 两张饼图挪到上面之后，这里回到最朴素的两栏，
           同一天又要求「时间运行分析 最长游戏时长排名 split隔开两卡片一定px」——
           即两卡片之间用一条可拖的 split 隔开，**宽度保持在固定 px 量级**）。

           为什么是「一定 px」而不是百分比：拖出来的宽度应该是固定的那个量，
           窗口变大变小不该把两张卡片一起拉宽拉窄（这与 /works 那套 split 同源）。
           默认/上下限都是 px 常量，再夹一个「占可用宽度 15%~85%」的比例兜底 ——
           这是给窄窗口留的后路：固定 px 在极窄窗口下会出现 min>可用宽度的死结，
           夹一层比例后仍然拖得动。

            容器高度写死（用户 2026-11-28「外层卡片 容器大小写死」「split在容器里面」）：
            不再用 flex-1 吃剩余高度——那样首帧高度=0、量到后才弹开，
            n-split 的 pane 会闪一下。写死 480px 后 split 一进来就有确定尺寸，
            min/max 也确定，不会拉伸异常。 -->
      <div ref="chartsSplitEl" class="stats-split-host">
        <n-split
          direction="horizontal"
          class="stats-split"
          :size="chartsSplitSize"
          :min="chartsSplitMinStr"
          :max="chartsSplitMaxStr"
          :resize-trigger-size="1"
          @update:size="onChartsSplitSize"
        >
        <template #1>
          <!-- 左栏：一张卡片里上下两张图（2026-12-03 用户：「周一到周日 时间运行分析
               在同一张卡片上 不需要 split」）。上面 0-23 点时段分布，下面周一到周日横条。
               2026-12-13 用户「split隔开两卡片一定px」：这一栏右侧留 8px，
               配合右栏那 8px，中间那条 1px 分割条两侧各有固定间隔，
               两卡片不会紧贴在一起（与上面两张饼图的口径一致）。 -->
          <div class="stats-pane stats-pane--left flex flex-col min-h-0">
            <MetaSection icon="i-lucide-clock" title="时间运行分析" class="stats-fill-card" body-class="stats-body-fill">
              <template #actions>
                <span class="text-xs text-tertiary whitespace-nowrap">按小时 · 本地时间</span>
              </template>

              <!-- 上半：24 小时时段分布 -->
              <div class="stats-chart-half stats-chart-half--hours">
                <p v-if="stats.hoursError" class="m-0 text-xs text-tertiary">{{ stats.hoursError }}</p>
                <!-- 时段分布只能来自会话表：一条会话都没有时，24 个 0 的图没有意义 -->
                <div v-else-if="!stats.hasSessionData" class="stats-empty-chart">
                  <span class="i-lucide-clock icon-lg text-tertiary" aria-hidden="true" />
                  <p class="m-0 text-xs text-tertiary text-center leading-relaxed">
                    还没有时段数据。<br />
                    从这一版开始会记录每次启动的时间区间，玩过一次之后这里就有分布了。
                  </p>
                </div>
                <HourDistributionChart v-else :hours="stats.hours" :loading="stats.loading && !stats.loaded" />
              </div>

              <!-- 下半：周一到周日（同一张卡片里，无 split、无标题文字） -->
              <div class="stats-chart-half stats-chart-half--weekday">
                <p v-if="stats.daysError" class="m-0 text-xs text-tertiary">{{ stats.daysError }}</p>
                <WeekdayDurationChart
                  v-else
                  :days="stats.days"
                  :loading="stats.loading && !stats.loaded"
                />
              </div>
            </MetaSection>
          </div>
        </template>

        <template #resize-trigger>
          <StatsSplitBar direction="vertical" />
        </template>

        <template #2>
          <!-- 右栏：名次列表，独占整个右栏（2026-12-13 用户「最长游戏时长排名」留在下方）。
               完整的按时长排序（饼图只截前 5 + 其他，这里仍是完整前 10）
               左侧 8px 内边距：与左栏那 8px 一起构成中间那条固定间隔。 -->
          <div class="stats-pane stats-pane--right flex flex-col min-h-0">
            <MetaSection icon="i-lucide-trophy" title="最长游戏时长排名" class="stats-fill-card" body-class="stats-body-fill">
              <template #actions>
                <span class="text-xs text-tertiary whitespace-nowrap">按时长 · 前 {{ RANK_LIMIT }} 名</span>
              </template>
              <p v-if="stats.ranksError" class="m-0 text-xs text-tertiary">{{ stats.ranksError }}</p>
              <n-scrollbar v-else class="stats-ranks-scroll flex-1 min-h-0">
                <WorkRankList
                  :ranks="stats.ranks"
                  :loading="stats.loading && !stats.loaded"
                  @select="openRankWork"
                />
              </n-scrollbar>
            </MetaSection>
          </div>
        </template>
      </n-split>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, h, nextTick, onActivated, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NDatePicker, NGi, NGrid, NNumberAnimation, NScrollbar, NSelect, NSkeleton, NSplit, NTooltip } from 'naive-ui'
import type { SelectRenderLabel } from 'naive-ui'
import MetaSection from '../components/meta/MetaSection.vue'
import DayDurationChart from '../components/stats/DayDurationChart.vue'
import DayHeatmapChart from '../components/stats/DayHeatmapChart.vue'
import HourDistributionChart from '../components/stats/HourDistributionChart.vue'
import StatsSplitBar from '../components/stats/StatsSplitBar.vue'
import TagSharePieChart from '../components/stats/TagSharePieChart.vue'
import TagWordCloud from '../components/stats/TagWordCloud.vue'
import WeekdayDurationChart from '../components/stats/WeekdayDurationChart.vue'
import WorkRankList from '../components/stats/WorkRankList.vue'
import WorkSharePieChart from '../components/stats/WorkSharePieChart.vue'
import SegmentedControl from '../components/ui/SegmentedControl.vue'
import SourceIcon from '../components/ui/SourceIcon.vue'
import { LIBRARY_SOURCES } from '../services/sources'
import { RANK_LIMIT, useStatsStore } from '../stores/statsStore'
import type { LibrarySource } from '../services/libraryService'
import type { PlayWorkRank, StatsSource } from '../services/statsService'
import { useMetaStore } from '../stores/metaStore'
import { useLibraryStore } from '../stores/libraryStore'
import { formatDuration } from '../utils/statsChart'

const stats = useStatsStore()
const router = useRouter()
const meta = useMetaStore()
const library = useLibraryStore()

/** 点排名行：先 loadById（缓存优先），成功后跳作品详情页（与游戏库点封面同一套流程） */
async function openRankWork(item: PlayWorkRank) {
  await meta.loadById(item.workId, false, item.source as LibrarySource)
  if (meta.work) await router.push('/works')
}

// ===== 单日运行时长：柱状图 / 热力图切换 =====

type DayView = 'bar' | 'heatmap'
const dayView = ref<DayView>('bar')
const dayViewOptions = [
  { label: '柱状图', value: 'bar' },
  { label: '热力图', value: 'heatmap' },
]

/** 区间档位：分段滑块（dsh-ui-design 分段控件，2026-12-17 用户「年月选择使用 skill 滑块样式」） */
const RANGE_MODE_OPTIONS = [
  { value: 'week', label: '本周' },
  { value: 'month', label: '本月' },
  { value: 'year', label: '今年' },
  { value: 'all', label: '全部' },
]

/** 刷新按钮：library 工具条同款浅底圆角按钮（40px 高、10px 圆角、浅色底 + 细描边） */
const statsToolButtonStyle: Record<string, string> = {
  height: '40px',
  padding: '0 14px',
  borderRadius: '10px',
  fontSize: '13px',
  fontWeight: '500',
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

function setDayView(value: string | number) {
  dayView.value = value === 'heatmap' ? 'heatmap' : 'bar'
}

// ===== 标签分布：饼图 / 词云切换（2026-12-17 用户要求保留饼图 + 新增词云） =====

type TagView = 'pie' | 'cloud'
const tagView = ref<TagView>('pie')
const tagViewOptions = [
  { value: 'pie', label: '饼图', icon: 'i-lucide-pie-chart' },
  { value: 'cloud', label: '词云', icon: 'i-lucide-cloud' },
]

/** SegmentedControl 的 update:modelValue 是宽类型（string | number | boolean），这里收敛回两档 */
function setTagView(value: string | number | boolean | null) {
  tagView.value = value === 'cloud' ? 'cloud' : 'pie'
}

// ===== 区间选择 =====

/** n-date-picker 的 daterange 值：[from, to]；null/[] 表示清空 */
const rangeValue = ref<[string, string] | null>(
  stats.from && stats.to ? [stats.from, stats.to] : null
)

/** store 里的区间被外部改动（快捷按钮、重置）时，把选择器同步过来 */
watch(
  () => [stats.from, stats.to] as const,
  ([from, to]) => {
    const next = from && to ? ([from, to] as [string, string]) : null
    const current = rangeValue.value
    // 值相同就不要写回去：n-date-picker 会因此重渲染并闪一下
    if (next && current && next[0] === current[0] && next[1] === current[1]) return
    if (!next && !current) return
    rangeValue.value = next
  }
)

/** 选完区间就重算；清空 = 不限时间（看全部） */
function handleRangeChange(value: [string, string] | null) {
  // 手动挑区间 = 不属于任何自然周期档，让三块退出选中态（否则日历显示 3-1~3-8
  // 而「本月」还亮着，用户会以为没生效）。
  stats.clearRangeMode()
  if (!value || value.length !== 2) {
    void stats.setRange('', '')
    return
  }
  void stats.setRange(value[0], value[1])
}

/**
 * 块状区间选择器的切换（2026-12-10）。
 *
 * 四档：本周 / 本月 / 今年 / 全部。
 *   · 前三档走 store 的 useThisWeek / useThisMonth / useThisYear（自然周期，见 store 注释）；
 *   · 「全部」= 两个空串（后端按"不限"处理）—— 不用「近 365 天」代替：
 *     那样更早的记录会被悄悄截掉，而用户点「全部」时想看的就是**所有**数据。
 *     它同样让三档自然周期退出选中态，所以 rangeMode 记成 custom。
 */
async function onRangeModeChange(value: string | number | boolean | null) {
  if (value === 'week') return void stats.useThisWeek()
  if (value === 'month') return void stats.useThisMonth()
  if (value === 'year') return void stats.useThisYear()
  if (value === 'all') return void stats.useAll()
}

/** Date → YYYY-MM-DD（本地时区；toISOString 是 UTC，会差一天，绝对不能用） */
function toLocalDay(date: Date): string {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

// ===== 来源过滤 =====

// 来源名称与顺序统一从 services/sources.ts 的 LIBRARY_SOURCES 取（以后加来源只改那一处）
const sourceOptions = [
  { label: '全部来源', value: '' },
  ...LIBRARY_SOURCES.map((item) => ({ label: item.label, value: item.value })),
]

/**
 * 来源下拉的 label 渲染（2026-12-17）：n-select 的 render-label 同时用于
 * 「选中态显示」与「下拉选项」，所以两处都会带上数据源图标。
 * 图标用本地打包的 SourceIcon（CSS mask + currentColor 跟随文字颜色与明暗主题）；
 * 「全部来源」没有来源，用 i-lucide-layers 占位，保持各选项文字左对齐。
 * ⚠️ 这里的 VNode 由 n-select 渲染，拿到的是全局作用域，所以样式用 UnoCSS 工具类而不是 scoped CSS。
 */
const renderSourceLabel: SelectRenderLabel = (option) => {
  const raw = option as { value?: string | number; label?: unknown }
  const value = raw.value == null ? '' : String(raw.value)
  const label = typeof raw.label === 'string' ? raw.label : value
  return h('span', { class: 'inline-flex items-center gap-1.5 min-w-0' }, [
    value
      ? h(SourceIcon, { source: value, size: 14 })
      : h('span', { class: 'i-lucide-layers icon-xs shrink-0', 'aria-hidden': 'true' }),
    h('span', { class: 'truncate min-w-0' }, label),
  ])
}

function handleSourceChange(value: string) {
  void stats.setSource(value as StatsSource)
}

// ===== 总览卡片 =====
//
// 五格数字统一在这里算好（模板里只 v-for），这样加一格只需要改这个数组。
// 数字用 NNumberAnimation 做动画（用户 2026-11-28「游玩统计数字使用naive ui的数值动画」）：
//   · animationValue = 动画终值（纯数字）
//   · format(value)  = 把动画过程中的中间值格式化成显示文本
//   · isDash         = 数据为 0 / 无会话时显示「—」不动画
//
// 时长单位（2026-12-02 用户口径，取代 2026-11-28 的"12.3 小时"写法）：
//   「总时间数(单位分钟)/60 = <num-h> h，mod 60 = <num-min> min，两个数字显示，
//     分别应用加载数字加载动画」
// 也就是：总分钟数 = round(秒 / 60)；hours = 总分钟数 / 60（整除，向下取整），
// minutes = 总分钟数 mod 60。两段各自一个 NNumberAnimation（模板里 stat.split 那一支）。
// 为什么用 split 而不是一个 "12 h 34 min" 的字符串：用户要求两个数字**分别**做动画，
// 一个组件只能产出一个动画值。

/** 秒 → { hours, minutes }：先归到分钟，再整除 60 与取模 */
function splitHoursMinutes(seconds: number): { hours: number; minutes: number } {
  const totalMinutes = Math.max(0, Math.round((seconds || 0) / 60))
  return { hours: Math.floor(totalMinutes / 60), minutes: totalMinutes % 60 }
}

/**
 * 时长格的两条边界文案（用户 2026-12-05：
 * 「考虑时长为零和hour为零的情况 全为零显示暂时没有游玩记录 hour为零只显示min」）。
 *
 * · 全为零 = 这段区间一次都没玩 → 不画 "0 h 0 min"，直接说「暂时没有游玩记录」；
 * · hour 为 0 但 min 不为 0 → 只画 min 那一段（"37 min"，不写 "0 h"）；
 * · 还有第三种零：秒数 > 0 但四舍五入到 0 分钟（不足 30 秒那种）——
 *   两段都是 0 却不是"没玩过"，写 "0 min" 会像没记录，所以显示「不到 1 分」。
 */
const EMPTY_PLAY_TEXT = '暂时没有游玩记录'
const SUB_MINUTE_TEXT = '不到 1 分'

/**
 * 总览一格的形状。刻意把 split / animationValue / format 都**始终存在**
 * （不用的那一套填空值），这样模板里不必依赖"可选属性"的窄化，
 * vue-tsc 也就不用为 `stat.split?.hours` 这类写法做额外断言。
 */
interface OverviewCard {
  key: string
  icon: string
  label: string
  isDash: boolean
  hint: string
  /** 时长类：h 与 min 两段各自动画；非时长类为 null */
  split: { hours: number; minutes: number } | null
  /** 整段区间一次都没玩：时长格不画 "0 h 0 min"、也不画「—」，直接说这句话 */
  emptyText: string
  /** 有记录但不足一分钟（四舍五入到 0 min）：显示这个而不是 "0 min" */
  subMinuteText: string
  /** 非时长类的动画终值（时长类填 0，模板走另一支） */
  animationValue: number
  /** 非时长类的格式化（时长类填空实现，模板走另一支） */
  format: (v: number) => string
}

/**
 * 这段区间是不是"一次都没玩"：时长、次数全为 0。
 * 只有这一种全零才说「暂时没有游玩记录」；像"有时长但没会话"（老数据）
 * 或"秒数不足一分钟"都不属于它，各有各的文案。
 *
 * ⚠️ 还要排除两种"看起来全零、其实不是没玩"的情况：
 *    ① 还没加载完（首帧 overview 是空对象，全零）；
 *    ② 总览接口失败（这时说"没有游玩记录"是在误导，该让它显示失败态）。
 */
const noPlayAtAll = computed(() => {
  if (!stats.loaded || stats.overviewError) return false
  const o = stats.overview
  return o.totalSeconds <= 0 && o.sessionCount <= 0
})

/**
 * 老数据才适用的补充说明（"仅早期记录时无此项"）：
 * 整段都没玩、或者总览根本没取到时都不该挂上去 —— 那两种情况说这句是误导。
 */
function emptyHint(text: string): string {
  return noPlayAtAll.value || stats.overviewError ? '' : text
}

const overviewCards = computed<OverviewCard[]>(() => {
  const o = stats.overview
  return [
    {
      key: 'total',
      icon: 'i-lucide-hourglass',
      label: '总时长',
      split: splitHoursMinutes(o.totalSeconds),
      animationValue: 0,
      format: () => '',
      isDash: o.totalSeconds <= 0,
      emptyText: noPlayAtAll.value ? EMPTY_PLAY_TEXT : '',
      subMinuteText: SUB_MINUTE_TEXT,
      hint: o.activeDays > 0 ? `${o.activeDays} 天有记录` : '',
    },
    {
      key: 'sessions',
      icon: 'i-lucide-repeat-2',
      label: '游玩次数',
      split: null,
      animationValue: o.sessionCount,
      format: (v: number) => `${Math.round(v)} 次`,
      isDash: o.sessionCount <= 0,
      emptyText: '',
      subMinuteText: '',
      hint: o.sessionCount > 0 ? `平均 ${avgSessionText.value}` : emptyHint('仅早期记录时无此项'),
    },
    {
      key: 'activeDays',
      icon: 'i-lucide-calendar-days',
      label: '活跃天数',
      split: null,
      animationValue: o.activeDays,
      format: (v: number) => `${Math.round(v)} 天`,
      isDash: o.activeDays <= 0,
      emptyText: '',
      subMinuteText: '',
      hint: o.activeDays > 0 ? `平均每天 ${formatDuration(dailyAvg.value)}` : '',
    },
    {
      key: 'works',
      icon: 'i-lucide-gamepad-2',
      label: '玩过的作品',
      split: null,
      animationValue: o.workCount,
      format: (v: number) => `${Math.round(v)} 款`,
      isDash: o.workCount <= 0,
      emptyText: '',
      subMinuteText: '',
      hint: o.workCount > 0 ? '按区间内有时长的作品算' : '',
    },
    {
      key: 'longest',
      icon: 'i-lucide-timer',
      label: '最长一次',
      split: splitHoursMinutes(o.longestSessionSeconds),
      animationValue: 0,
      format: () => '',
      isDash: o.longestSessionSeconds <= 0,
      // 时长格（总时长 / 最长一次）同一个口径：整段一次都没玩就说这句话，
      // 不画「0 h 0 min」也不画「—」（「—」是"没有这一项"，不是"没有玩过"）。
      emptyText: noPlayAtAll.value ? EMPTY_PLAY_TEXT : '',
      subMinuteText: SUB_MINUTE_TEXT,
      hint: o.longestSessionSeconds > 0 ? '' : emptyHint('仅早期记录时无此项'),
    },
  ]
})

/** 单次平均时长：总时长 ÷ 次数（只统计有会话的那些段） */
const avgSessionText = computed(() => {
  const { totalSeconds, sessionCount } = stats.overview
  if (sessionCount <= 0 || totalSeconds <= 0) return '—'
  return formatDuration(totalSeconds / sessionCount)
})

/** 活跃日平均：总时长 ÷ 活跃天数 */
const dailyAvg = computed(() => {
  const { totalSeconds, activeDays } = stats.overview
  if (activeDays <= 0) return 0
  return totalSeconds / activeDays
})

/** 单日卡片右上角：这段区间一共多久 / 覆盖多少天 */
const daysSummary = computed(() => {
  if (!stats.days.length) return ''
  const total = stats.days.reduce((sum, item) => sum + item.seconds, 0)
  return `共 ${formatDuration(total)} · ${stats.days.length} 天`
})

/**
 * 标签分布卡片右上角：多少个标签 / 覆盖多少部作品。
 *
 * 为什么两个数都写：饼图的切片是"标签"，但用户真正关心的是"这些标签覆盖了
 * 多少部我玩过的游戏"。注意**作品数不等于 slices 求和再相减** —— 一个作品带多个标签时
 * 会在每个标签里各计一次，所以那列之和大于实际作品数。这里说的"作品"直接取区间内
 * 有时长的作品数（overview.workCount），与饼图标签计数是两个口径，不能混。
 */
const tagSummary = computed(() => {
  const withWorks = stats.tagCounts.filter((item) => item.works > 0)
  if (!withWorks.length) return ''
  const total = stats.overview.workCount
  return total > 0
    ? `${withWorks.length} 个标签 · 覆盖 ${total} 部作品`
    : `${withWorks.length} 个标签`
})

/**
 * 会话记录的起点说明：告诉用户"哪天之前的次数/时段是缺的"。
 * sessionsSince 是会话表里最早的一条启动时间（RFC3339）。
 */
const sessionsSinceText = computed(() => {
  const raw = stats.overview.sessionsSince
  if (!raw) return '从这一版开始记录后，这里会有次数与时段分布。'
  const since = new Date(raw)
  if (Number.isNaN(since.getTime())) return ''
  const day = toLocalDay(since)
  return `${day} 起才有"次数"与"时段分布"。`
})

// ===== 两处可拖的 split（用户 2026-11-28：「可以通过split调整排布
//          每一张卡片的间隔都可以用split调整布局」）=====
//
// 结构（2026-12-13 定稿）：
//   A. 两张饼图之间：横向 split，左「标签分布」/ 右「时长占比」；
//   B. 下半区：横向 split，左「时间运行分析」/ 右「最长游戏时长排名」。
// 两处都是 px 口径（用户 2026-12-13「split隔开两卡片一定px」）：
// 拖出来的宽度是固定的那个量，窗口变大变小不该把两张卡片一起拉宽拉窄。
//
// 与 /works 那套同源：分割条 1px + hover 才亮（StatsSplitBar）。
// 这里**不往 localStorage 存**：分析页每次进来都该是完整可见的默认布局，
// 用户临时调一下版式不必跨会话保留。

/** 左栏宽度 A（运行分析）；0 = 还没拖过，用默认 */
const chartsSplitPx = ref(0)
/** 左栏宽度 B（标签分布那张饼图）；0 = 还没拖过，用默认 */
const pieSplitPx = ref(0)

/**
 * 两行 split 的默认左栏宽度：**可用宽度的一半**（2026-12-13 用户
 * 「初始卡片左右排布与上方一致」+「宽度」）。
 *
 * 为什么不再写死 480 / 460：两行各自写死一个数，实际渲染会被 pane2 的最小内容宽度
 * 挤掉一点（实测底部那行 flex-basis 480px 被压成 456px），于是上下两行的
 * 分割条与卡片边界差几个像素 —— 用户一眼就看出来了。改成同一个公式后，
 * 两行的默认位置在数学上完全相等，分割条上下对齐。
 *
 * `- 1` 是那 1px 分割条本身：可用宽度是 hostWidth - triggerSize，
 * 两栏各要一半，所以左栏 = (hostWidth - 1) / 2。
 * 量不到宽度时（首帧）退回 460 这个经验值，随后 nextTick 就会校正。
 */
function defaultSplitPx(hostWidth: number): number {
  if (!Number.isFinite(hostWidth) || hostWidth <= 0) return 460
  return Math.floor((hostWidth - SPLIT_TRIGGER_SIZE) / 2)
}

/** 分割条宽度（与模板里 :resize-trigger-size 必须一致） */
const SPLIT_TRIGGER_SIZE = 1

/** 运行分析左栏最小宽度 */
const CHARTS_SPLIT_MIN = 280
/** 运行分析左栏最大宽度（写死，不随宿主宽度漂移） */
const CHARTS_SPLIT_MAX = 820

/** 饼图行左栏最小宽度：再窄环就成了一个点、图例也放不下 */
const PIE_SPLIT_MIN = 260
/** 饼图行左栏最大宽度 */
const PIE_SPLIT_MAX = 900

/**
 * 两处的 min / max 都写死固定 px（用户 2026-11-28「下边界确定 写死 防止split拉伸异常」）：
 * 之前 max 是 computed（依赖 ResizeObserver 量到的宿主尺寸），首帧宿主宽度=0
 * → max 塌成与 min 相同 → 默认尺寸被钳到下限 → 量到宿主后跳一下。
 * 写死后 n-split 的拖拽边界不再随窗口/侧栏变化而漂移，也不会首帧闪烁。
 *
 * ⚠️ 但纯 px 在**极窄窗口**会死锁：可用宽度小于 min 时，naive 会把尺寸夹到
 * containerUsableSize，pane 挤成一条。所以下面每次换算时再用
 * [15%, 85%] 的可用宽度二次夹一遍 —— px 是主口径，比例只是窄窗兜底。
 */
const chartsSplitMinStr = `${CHARTS_SPLIT_MIN}px`
const chartsSplitMaxStr = `${CHARTS_SPLIT_MAX}px`
const pieSplitMinStr = `${PIE_SPLIT_MIN}px`
const pieSplitMaxStr = `${PIE_SPLIT_MAX}px`

/** 可用宽度里留给"另一栏"的最低比例（窄窗兜底用） */
const SPLIT_MIN_RATIO = 0.15
const SPLIT_MAX_RATIO = 0.85

/** 主栏可用宽度的测量值（px，0 = 还没量到） */
const chartsSplitHostWidth = ref(0)
const pieSplitHostWidth = ref(0)

/** 一个 pane 的实际宽度：优先用户拖的值，否则默认值，再被 px 上下限与比例上下限夹住 */
function clampSplitPx(value: number, fallback: number, min: number, max: number, hostWidth: number): number {
  const target = value > 0 ? value : fallback
  let low = min
  let high = max
  if (hostWidth > 0) {
    // 比例兜底只用来**放宽**边界（窄窗时把 min 压下去），不会把正常窗口的 px 边界收紧
    low = Math.min(min, hostWidth * SPLIT_MIN_RATIO)
    high = Math.max(low, Math.min(max, hostWidth * SPLIT_MAX_RATIO))
  }
  return Math.max(low, Math.min(target, high))
}

const splitMeasured = ref(false)

/**
 * 传给横向 n-split 的 size（时段图宽度，px 口径）。
 * 首帧没量到宽度时用 '100%' 兜底（否则 max 会塌到 min，默认尺寸被钳住）。
 */
const chartsSplitSize = computed(() => {
  if (!splitMeasured.value) return '100%'
  return `${clampedChartsPx.value}px`
})

const clampedChartsPx = computed(() =>
  clampSplitPx(
    chartsSplitPx.value,
    defaultSplitPx(chartsSplitHostWidth.value),
    CHARTS_SPLIT_MIN,
    CHARTS_SPLIT_MAX,
    chartsSplitHostWidth.value,
  ),
)

/** 拖动 A：时段图宽度 */
function onChartsSplitSize(size: string | number) {
  const px = typeof size === 'number' ? size : Number.parseFloat(size)
  if (!Number.isFinite(px)) return
  chartsSplitPx.value = Math.round(px)
}

/**
 * 传给饼图行 n-split 的 size（标签分布那张的宽度，px 口径）。
 *
 * 与 A **共用同一个默认公式**（可用宽度的一半）：这样上下两行的分割条在初始状态
 * 严丝合缝地对齐（用户 2026-12-13「初始卡片左右排布与上方一致」）。
 * 拖动仍然各自独立 —— 两行是两个独立的 split，各拖各的。
 */
const pieSplitSize = computed(() => {
  if (!splitMeasured.value) return '100%'
  return `${clampedPiePx.value}px`
})

const clampedPiePx = computed(() =>
  clampSplitPx(
    pieSplitPx.value,
    defaultSplitPx(pieSplitHostWidth.value),
    PIE_SPLIT_MIN,
    PIE_SPLIT_MAX,
    pieSplitHostWidth.value,
  ),
)

/** 拖动 B：两张饼图之间的宽度 */
function onPieSplitSize(size: string | number) {
  const px = typeof size === 'number' ? size : Number.parseFloat(size)
  if (!Number.isFinite(px)) return
  pieSplitPx.value = Math.round(px)
}

/** 两个宿主容器：量可用宽度（只用于窄窗兜底与首帧判断） */
const chartsSplitEl = ref<HTMLElement | null>(null)
const pieSplitEl = ref<HTMLElement | null>(null)

/**
 * 量两个 split 宿主的可用宽度。
 *
 * 为什么要量：px 上下限是主口径，但窄窗口下「min > 可用宽度」会让 pane 挤成一条，
 * 那时必须用比例放宽边界。窗口缩放、侧栏折叠都会改可用宽度，所以 resize 与
 * ResizeObserver 两条都挂（侧栏折叠不改窗口尺寸，单靠 resize 会漏）。
 */
function measureSplitHosts() {
  chartsSplitHostWidth.value = chartsSplitEl.value?.getBoundingClientRect().width ?? 0
  pieSplitHostWidth.value = pieSplitEl.value?.getBoundingClientRect().width ?? 0
}

let splitHostObserver: ResizeObserver | null = null

// 每次进入页面都自动刷新（用户 2026-11-28「每次进入stats界面自动刷新」）：
// onMounted 覆盖首次进入，onActivated 覆盖 keep-alive 缓存页面被重新激活。
// 不判断 loaded —— 用户可能离开后回来玩了游戏，数据已变旧，每次都该拉新的。
onMounted(() => {
  void stats.load()
  // 排名行的 2:3 小封面复用游戏库本地封面缓存（libraryStore.coverFor）
  void library.load()
  window.addEventListener('resize', measureSplitHosts)
  if (typeof ResizeObserver !== 'undefined') {
    if (!splitHostObserver) splitHostObserver = new ResizeObserver(() => measureSplitHosts())
    if (chartsSplitEl.value) splitHostObserver.observe(chartsSplitEl.value)
    if (pieSplitEl.value) splitHostObserver.observe(pieSplitEl.value)
  }
  void nextTick().then(() => {
    measureSplitHosts()
    splitMeasured.value = true
  })
})

onUnmounted(() => {
  window.removeEventListener('resize', measureSplitHosts)
  splitHostObserver?.disconnect()
  splitHostObserver = null
})

onActivated(() => {
  void stats.load()
})
</script>

<style scoped>
/* ===== 卡片圆角（2026-12-13 用户「将stats界面的卡片改为圆角」）=====
   全站卡片在 naiveTheme.ts 的 Card 段里是 borderRadius: '0'（方形，2026-11-25 定），
   这条**只在本页**覆盖 —— 用户这次点名的是 stats 界面，别的页面不动。

   为什么用 scoped + :deep 而不是改主题：主题是全局的，改一处会影响游戏库、作品页、
   设置页的所有卡片；而这条需求的范围只有数据分析页。

   半径取 10px：与项目里 Popover / Dropdown 那几处的 10px 同档（见 naiveTheme.ts），
   在 12~16px 内边距的卡片上刚好是"圆角但不像胶囊"。

   ⚠️ 圆角卡片里如果有贴边的子元素（分割线、滚动条）会露直角，所以一并把
   naive 给的 overflow 打开：n-card 内部是 border-box，圆角裁切需要 overflow: hidden。 */
.stats-body :deep(.n-card) {
  border-radius: 10px;
  overflow: hidden;
}

/* 同一条圆角也要给 n-scrollbar 的滚动内容让出角落：卡片里的滚动区是直角的，
   贴到卡片右下角时会顶掉圆角那一块（视觉上一个黑角）。这里不做额外裁切，
   只是把滚动区右边留 1px，避免滚动条压在圆角弧线上。 */
.stats-body :deep(.n-card .n-scrollbar-rail--vertical) {
  right: 1px;
}

/* ===== 来源筛选下拉：选中态里图标与名称垂直居中（2026-12-17）=====
   n-select 的 render-label 在两处渲染：下拉选项（naive 本身是 flex 居中，没问题）与
   选中态显示（.n-base-selection-input__content 是普通文本容器，行高 1.5）。
   把含图标（14px）的 inline-flex 放进文本容器会按图标底边对齐基线、略偏上；
   这里把选中文本容器改成 flex 居中，图标 + 文字与右侧下拉箭头同一水平线。 */
.source-select :deep(.n-base-selection-input__content) {
  display: flex;
  align-items: center;
}

/* ===== 两张饼图那一行（2026-12-13）=====
   用户要求「使用与单日运行时长一样大的新卡片 排布在单日运行时长卡片下方 左右排布」，
   随后定「把两张卡片换过来：时长占比改到右边」—— 即 **左标签分布、右时长占比**；
   再后来「保持当前间隔但在中间添加 split」—— 间隔仍是 16px，但中间换成一条能拖的线。
   · 左右宽度：n-split 的 size 是 px（默认 460、夹 [260,900]），窄窗按 15%~85% 兜底；
   · 高度一样大：不写死像素，靠"同样的卡片结构 + 同样的图表高度"自然相等 ——
     单日那张的图表是 StatsChart 240px，这里的 .stats-pie-chart 也是 240px，
     卡片头、内边距都由同一个 MetaSection 提供，所以两边总高一模一样。
     写死一个具体高度反而会在换主题/换字体时错位。
   ⚠️ 窗口很窄时（< 720px 内容宽）饼图还能看、图例放不下，所以按容器宽度切到单列 ——
      用容器查询不用 @media（侧栏折叠也会改内容宽度，而 @media 看不见那种变化，见项目规则）。 */
.stats-body {
  container-type: inline-size;
  container-name: stats-body;
}

.stats-pie-row {
  display: flex;
  min-height: 0;
}

/* 这一行的 split 撑满整行宽度；高度由卡片自己决定 */
.stats-pie-split {
  flex: 1;
  min-width: 0;
  min-height: 0;
}

/* pane：中间那条 1px 分割条两侧各 8px 内边距 —— 合起来视觉间隔仍是原来的 16px
   （用户「保持当前间隔」）。首尾两侧不加，贴齐页面边。
   ⚠️ 这里必须用**显式的 --left / --right 类**，不能写 :nth-child(1)/(3)：
   每个 pane 的根就是那个 div 本身，它在 pane 里永远是 first-child（pane 只有它一个子元素），
   所以 nth-child 判断"左还是右"必然失灵（踩过：右侧 padding 完全没生效，
   两张卡的间隔变成了 8px）。 */
.stats-pie-pane {
  height: 100%;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.stats-pie-pane--left {
  padding-right: 8px;
}

.stats-pie-pane--right {
  padding-left: 8px;
}

/* 卡片撑满 pane（高度由 pane 决定，两张因此等高） */
.stats-pie-card {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.stats-pie-card :deep(.n-card-content) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* 单列：拖拽没有意义了，直接隐藏分割条、内边距归零，视觉上回到两张独立卡片 */
@container stats-body (max-width: 720px) {
  .stats-pie-split :deep(.n-split__resize-trigger-wrapper) {
    display: none;
  }

  .stats-pie-pane--left,
  .stats-pie-pane--right {
    padding: 0;
  }
}

/* 饼图盒子：高度与单日运行时长的 StatsChart 一致（240px），这样两张卡片总高相同。
   必须给确定高度 —— 饼图要按盒子算半径，flex-1 会让它跟着内容多少伸缩。 */
.stats-pie-chart {
  height: 240px;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* 饼图的空态/错误态：占住与图表同样的高度，避免卡片塌成一条 */
.stats-pie-empty {
  height: 240px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
}

/* 总览小格：不加边框/底色（它就在卡片 body 里），靠留白与标签层级区分 */
.stat-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

/* 数字：大一号、等宽数字（tabular-nums 让"12 h"与"3 min"纵向对齐） */
.stat-value {
  font-size: 17px;
  font-weight: 600;
  line-height: 1.25;
  font-variant-numeric: tabular-nums;
}

/* 时长类（h + min 两段）：两个数字共享同一行字号，单位 / 间隔用小一号的灰字。
   两段各自是独立的 n-number-animation —— 用户 2026-12-02 要求"分别应用数字动画"。
   .stat-value--minutes 只是给第二段一点视觉区分（同字号、同字重，靠单位标签分开）。 */
.stat-value--split {
  display: inline-flex;
  align-items: baseline;
  gap: 2px;
}

.stat-unit {
  margin-right: 6px;
  font-size: 11px;
  font-weight: 500;
  color: var(--color-text-tertiary);
  font-variant-numeric: normal;
}

.stat-unit:last-child {
  margin-right: 0;
}

/* 时长格"暂时没有游玩记录"：这句是话不是数字，字号降一档、不参与等宽数字对齐；
   min-height 与 .stat-value 的一行同高（17px × 1.25），避免下面 hint 的位置跳一下。 */
.stat-empty {
  display: flex;
  align-items: center;
  min-height: 21px;
  font-size: 13px;
  font-weight: 500;
  line-height: 1.3;
}

/* 页面宽度：与 library 页统一为 1280px（2026-12-17 用户「stats 相关 css 统一 library 界面」） */
.stats-page {
  max-width: 1280px;
}

/* 工具条卡片：卡片头允许换行（控件统一成大尺寸后，窄窗口一行放不下时动作区折到下一行） */
.stats-toolbar-card :deep(.n-card-header) {
  flex-wrap: wrap;
  row-gap: 10px;
  height: auto;
  min-height: 50px;
}

/* 日期区间 / 来源下拉：与 library 工具条同款胶囊形（999px 圆角、40px 高） */
.stats-range-picker :deep(.n-input),
.stats-range-picker :deep(.n-input__border),
.stats-range-picker :deep(.n-input__state-border),
.stats-source-select :deep(.n-base-selection),
.stats-source-select :deep(.n-base-selection-label),
.stats-source-select :deep(.n-base-selection__border),
.stats-source-select :deep(.n-base-selection__state-border) {
  border-radius: 999px !important;
}

/* 卡片间隔：用户 2026-12-03「游戏统计页面各个卡片间没有间隔」——
   左右两栏直接贴齐（中间只用 n-split 自带的 1px 分割线），
   右栏上下两张也用同一根 1px 线分隔，不再额外留白。 */

/* n-split 默认 display:flex + height:100%，补 min-height:0 让它能在 flex 列里收缩 */
.stats-split {
  min-height: 0;
}

/* split 宿主容器：高度写死（用户 2026-11-28「外层卡片 容器大小写死」）——
   不再 flex-1 吃剩余高度，给 split 一个固定大小的盒子，
   min/max 也确定，不会首帧闪烁或拉伸异常。 */
.stats-split-host {
  height: 480px;
  flex-shrink: 0;
}

/* 内层纵向 split：填满外层 split pane2 的高度（pane2 是普通块，必须显式 100% 高度，
   否则高度塌成 0 —— 与 /works 的 .works-split-scroll 同一教训） */
.stats-split-inner {
  height: 100%;
  min-height: 0;
  min-width: 0;
}

/* pane 内部变成 flex 列：卡片才能用 flex-1 吃掉 pane 的高度并自己开滚 */
.stats-pane {
  height: 100%;
  min-height: 0;
}

/* 下半区两栏之间的固定间隔（2026-12-13 用户「时间运行分析 于最长游戏时长排名
   仿照上方窗口split和卡片之间间隔」）——
   完全照抄上面那行两张饼图的口径：分割条 1px，两侧各 8px 内边距，合计 16px 视觉间隔。
   ⚠️ 用显式 --left / --right 类而不是 :nth-child：pane 的根就是这两个 div 自己，
   在各自的 pane 里永远是 first-child，nth-child 判断左右必然失灵。 */
.stats-pane--left {
  padding-right: 8px;
}

.stats-pane--right {
  padding-left: 8px;
}

/* 占满整块 pane 的卡片：header + body 都撑开，图表自适应剩余高度 */
.stats-fill-card {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* naive-ui 实际类名是 .n-card-content（不是 BEM 风的双下划线 .n-card__content）。 */
.stats-fill-card :deep(.n-card-content) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* 标签分布卡片（2026-12-10）：高度写死 320px —— 饼图需要确定高度才能算出半径，
   用 flex-1 的话它会跟着整页内容多少伸缩，切片大小不一致会让人误读占比。 */
/* 标签分布原来是「独占一整行、高度写死 320px」的 .stats-tags-card（2026-12-10）。
   2026-12-13 它并进 .stats-pie-row 之后那套样式整体删掉了 ——
   现在的高度由 .stats-pie-chart 的 240px 决定，宽度由 grid 的两列决定。 */

/* split 卡片的 body 也要是 flex 列：MetaSection 的 body 是普通块，
   不撑开的话 n-scrollbar / 图表的 flex-1 拿不到高度（会被 overflow:hidden 的 content 裁掉）。
   ⚠️ 必须写 :deep()：bodyClass 是字符串 prop，那个 div 不是子组件根元素，
   拿不到本组件的 data-v 属性（直接写 .stats-body-fill 永远匹配不上）。 */
.stats-fill-card :deep(.stats-body-fill) {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

/* 同一张卡片里上下两张图（用户 2026-12-03：「周一到周日 时间运行分析
   在同一张卡片上 不需要 split」）：各占一半（flex-1），中间一条极淡的虚线台阶。 */
.stats-chart-half {
  flex: 1 1 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.stats-chart-half--weekday {
  border-top: 1px dashed var(--color-border-light);
  padding-top: 6px;
  margin-top: 2px;
}

/* 时段图的文字空态：居中占位，别让卡片塌下去 */
.stats-empty-chart {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
}

/* 名次列表滚动区：被 split 拖小之后列表自己滚（naive n-scrollbar，与整页同一口径）。 */
.stats-ranks-scroll {
  min-height: 0;
}
</style>
