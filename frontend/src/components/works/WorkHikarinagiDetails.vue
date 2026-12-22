<!-- frontend/src/components/works/WorkHikarinagiDetails.vue
     Hikarinagi 源的附加区块（与 VNDB 的附加区块同一种排版口径）：
       - 角色（/galgames/{id}/characters：头像 / 译名 / 原名 / 定位 / 声优）
       - 制作人员（/galgames/{id}/staff：按职责分组，中文职责名）
       - 开发 / 发行（/galgames/{id}/producers：开发商 / 本地化 / 发行商）
       - 关联作品（/galgames/{id}/relations：点击跳到对应 Hikarinagi 作品）
     原始数据都在 raw_json 的 hikarinagi / hikarinagiCharacters / hikarinagiStaff /
     hikarinagiRelations / hikarinagiDevelopers / hikarinagiProducers 里。 -->
<template>
  <div class="hk-extra">
    <section v-if="show('characters') && characters.length" class="hk-block">
      <h3 class="hk-block-title">
        角色 <span class="hk-count">{{ characters.length }}</span>
      </h3>
      <ul class="hk-chars">
        <li v-for="ch in characters" :key="ch.character.id" class="hk-char">
          <div class="hk-char-avatar">
            <img
              v-if="ch.character.image?.url"
              :src="ch.character.image.url"
              :alt="displayName(ch.character)"
              loading="lazy"
              referrerpolicy="no-referrer"
            />
            <span v-else class="i-lucide-user-round" aria-hidden="true" />
          </div>
          <div class="hk-char-body">
            <div class="hk-row-head">
              <span class="hk-char-name">{{ displayName(ch.character) }}</span>
              <span v-if="subName(ch.character)" class="hk-sub">{{ subName(ch.character) }}</span>
              <span v-if="characterRoleLabel(ch.role)" class="hk-chip">{{ characterRoleLabel(ch.role) }}</span>
            </div>
            <p v-if="actorText(ch)" class="hk-line">声优：{{ actorText(ch) }}</p>
          </div>
        </li>
      </ul>
    </section>

    <section v-if="show('staff') && staffGroups.length" class="hk-block">
      <h3 class="hk-block-title">制作人员</h3>
      <dl class="hk-dl">
        <template v-for="group in staffGroups" :key="group.role">
          <dt>{{ group.label }}</dt>
          <dd>{{ group.names.join(' / ') }}</dd>
        </template>
      </dl>
    </section>

    <section v-if="show('producers') && producerGroups.length" class="hk-block">
      <h3 class="hk-block-title">开发 / 发行</h3>
      <dl class="hk-dl">
        <template v-for="group in producerGroups" :key="group.role">
          <dt>{{ group.label }}</dt>
          <dd>{{ group.names.join(' / ') }}</dd>
        </template>
      </dl>
    </section>

    <section v-if="show('relations') && relations.length" class="hk-block">
      <h3 class="hk-block-title">
        关联作品 <span class="hk-count">{{ relations.length }}</span>
      </h3>
      <ul class="hk-relations">
        <li v-for="rel in relations" :key="rel.galgame.id">
          <n-button text size="tiny" class="hk-rel-btn" @click="emit('open', String(rel.galgame.id))">
            <span class="hk-chip">{{ relationLabel(rel.relation) }}</span>
            <span class="hk-rel-title">{{ relationTitle(rel) }}</span>
            <span v-if="relationSub(rel)" class="hk-sub">{{ relationSub(rel) }}</span>
          </n-button>
        </li>
      </ul>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NButton } from 'naive-ui'
import type {
  HikarinagiCharacterEntry,
  HikarinagiEntityRef,
  HikarinagiProducerEntry,
  HikarinagiRelationEntry,
  HikarinagiStaffEntry,
} from '../../services/metaService'

const props = withDefaults(
  defineProps<{
    characters?: HikarinagiCharacterEntry[]
    staff?: HikarinagiStaffEntry[]
    relations?: HikarinagiRelationEntry[]
    producers?: HikarinagiProducerEntry[]
    /** 只渲染指定区块（角色放主栏、制作/关联放左窄栏）；不传 = 全部渲染 */
    sections?: Array<'characters' | 'staff' | 'relations' | 'producers'>
  }>(),
  { characters: () => [], staff: () => [], relations: () => [], producers: () => [], sections: undefined },
)

const emit = defineEmits<{ open: [id: string] }>()

function show(name: 'characters' | 'staff' | 'relations' | 'producers'): boolean {
  if (!props.sections) return true
  return props.sections.includes(name)
}

const characters = computed(() => props.characters ?? [])
const relations = computed(() => props.relations ?? [])

const CHARACTER_ROLE_LABELS: Record<string, string> = {
  MAIN: '主角',
  PRIMARY: '主要角色',
  SUPPORTING: '配角',
  GUEST: '客串',
}

const STAFF_ROLE_LABELS: Record<string, string> = {
  ANIMATION_DIRECTOR: '动画监督',
  ANIMATION_PRODUCTION: '动画制作',
  ANIMATION_SCRIPT: '动画剧本',
  ANIMATION_SUPERVISOR: '作画监督',
  ART: '原画',
  BACKGROUND: '背景',
  CG_SUPERVISOR: 'CG 监修',
  CHARACTER_DESIGN: '人物设定',
  COOPERATION: '协力',
  COVER_ART: '海报',
  DIRECTOR: '导演',
  EDITOR: '编辑',
  EXECUTIVE_PRODUCER: '制作总指挥',
  GAME_DESIGNER: '游戏设计师',
  GRAPHICS: '美工',
  INSERT_PERFORMANCE: '插入歌演出',
  LEVEL_DESIGN: '关卡设计',
  MECHANICAL_DESIGN: '机械设定',
  MUSIC: '音乐',
  ORIGINAL_WORK: '原作',
  PLANNING: '企划',
  PRODUCER: '制作人',
  PROGRAM: '程序',
  QC: 'QC',
  SCENARIO: '剧本',
  SD_ART: 'SD 原画',
  SERIES_COMPOSITION: '系列构成',
  SOUND_DIRECTOR: '音响监督',
  SUPERVISOR: '监修',
  THEME_COMPOSITION: '主题歌作曲',
  THEME_LYRICS: '主题歌作词',
  THEME_PERFORMANCE: '主题歌演出',
  TRANSLATOR: '翻译',
}

const PRODUCER_ROLE_LABELS: Record<string, string> = {
  DEVELOPER: '开发商',
  LOCALIZER: '本地化',
  PUBLISHER: '发行商',
}

const RELATION_LABELS: Record<string, string> = {
  SEQUEL: '续作',
  PREQUEL: '前作',
  SIDE_STORY: '外传',
  MAIN_STORY: '主线',
  VARIANT: '变体',
  MAIN_VERSION: '主要版本',
  COLLECTION: '合集',
  COLLECTED_WORK: '合集内作品',
  SAME_UNIVERSE: '同世界观',
  DIFFERENT_ADAPTATION: '不同改编',
  EXPANSION: '扩展',
  REMAKE: '重制',
  ORIGINAL: '原作',
  FAN_DISC: '粉丝盘',
  MAIN_GAME: '正传',
  SAME_SERIES: '同系列',
}

function labelOf(map: Record<string, string>, key?: string | null): string {
  if (!key) return ''
  return map[key] ?? key
}

function displayName(ref: HikarinagiEntityRef): string {
  return (ref.trans_name || ref.name || '').trim()
}

function subName(ref: HikarinagiEntityRef): string {
  const trans = (ref.trans_name || '').trim()
  const name = (ref.name || '').trim()
  return trans && name && trans !== name ? name : ''
}

function characterRoleLabel(role?: string): string {
  return labelOf(CHARACTER_ROLE_LABELS, role)
}

function actorText(ch: HikarinagiCharacterEntry): string {
  return (ch.actors ?? [])
    .map((actor) => displayName(actor))
    .filter(Boolean)
    .join(' / ')
}

function groupByRole<T extends { role?: string }>(
  items: T[] | undefined,
  nameOf: (item: T) => string,
  labels: Record<string, string>,
): Array<{ role: string; label: string; names: string[] }> {
  const groups = new Map<string, string[]>()
  for (const item of items ?? []) {
    const role = (item.role || '').trim() || 'other'
    const name = nameOf(item).trim()
    if (!name) continue
    const names = groups.get(role) ?? []
    if (!names.includes(name)) names.push(name)
    groups.set(role, names)
  }
  return Array.from(groups.entries()).map(([role, names]) => ({
    role,
    label: labelOf(labels, role),
    names,
  }))
}

const staffGroups = computed(() =>
  groupByRole(
    props.staff,
    (item) => displayName(item.person),
    STAFF_ROLE_LABELS,
  ),
)

const producerGroups = computed(() =>
  groupByRole(
    props.producers,
    (item) => {
      const name = displayName(item.producer)
      const note = (item.note || '').trim()
      return note ? `${name}（${note}）` : name
    },
    PRODUCER_ROLE_LABELS,
  ),
)

function relationLabel(relation?: string): string {
  return labelOf(RELATION_LABELS, relation)
}

function relationTitle(rel: HikarinagiRelationEntry): string {
  return (rel.galgame.trans_title || rel.galgame.origin_title || `#${rel.galgame.id}`).trim()
}

function relationSub(rel: HikarinagiRelationEntry): string {
  const parts: string[] = []
  const origin = (rel.galgame.origin_title || '').trim()
  if (origin && origin !== relationTitle(rel)) parts.push(origin)
  const date = (rel.galgame.release_date || '').trim()
  if (date) parts.push(date)
  return parts.join(' · ')
}
</script>

<style scoped>
.hk-extra {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.hk-block {
  min-width: 0;
}

.hk-block-title {
  margin: 0 0 12px;
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text-primary);
}

.hk-count {
  margin-left: 4px;
  font-size: 11px;
  font-weight: 400;
  color: var(--color-text-tertiary);
}

.hk-chars,
.hk-relations {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.hk-row-head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.hk-char-name,
.hk-rel-title {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text-primary);
}

.hk-sub {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.hk-chip {
  display: inline-flex;
  align-items: center;
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 11px;
  line-height: 1.6;
  color: var(--color-brand-text);
  background: color-mix(in srgb, var(--color-primary) 14%, transparent);
  white-space: nowrap;
}

.hk-line {
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  word-break: break-word;
}

.hk-chars {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 10px;
}

.hk-char {
  display: flex;
  gap: 10px;
  padding: 10px;
  border: 1px solid var(--color-border);
  border-radius: 12px;
  background: color-mix(in srgb, var(--color-bg-secondary) 55%, transparent);
}

.hk-char-avatar {
  width: 52px;
  height: 66px;
  flex-shrink: 0;
  border-radius: 8px;
  overflow: hidden;
  background: var(--color-bg-tertiary);
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--color-text-tertiary);
  font-size: 20px;
}

.hk-char-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.hk-char-body {
  min-width: 0;
}

.hk-dl {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 4px 12px;
  margin: 0;
  font-size: 12px;
}

.hk-dl dt {
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.hk-dl dd {
  margin: 0;
  color: var(--color-text-secondary);
}

.hk-rel-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  justify-content: flex-start;
  height: auto;
  padding: 2px 0;
  max-width: 100%;
}
</style>
