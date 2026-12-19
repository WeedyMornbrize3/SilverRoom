<!-- frontend/src/components/works/WorkVndbDetails.vue
     VNDB 源在「作品信息」tab 下方的附加区块：
       - 发行信息（POST /release：版本 / 平台 / 媒体 / 发行商 / 分级 / 引擎 / 备注）
       - 角色（POST /character：头像 / 原名 / 定位 / 特征标签）
       - 制作人员（/vn 返回的 staff，按职责分组）
       - 关联作品（relations，点击可跳到对应 VNDB 作品）
     原始数据都在 raw_json 的 vndb / vndbReleases / vndbCharacters 里。 -->
<template>
  <div class="vndb-extra">
    <section v-if="show('releases') && releases.length" class="vndb-block">
      <h3 class="vndb-block-title">
        发行信息 <span class="vndb-count">{{ releases.length }}</span>
      </h3>
      <ul class="vndb-list">
        <li v-for="rel in visibleReleases" :key="rel.id" class="vndb-release">
          <div class="vndb-row-head">
            <span class="vndb-release-title">{{ rel.title }}</span>
            <span v-if="rel.alttitle && rel.alttitle !== rel.title" class="vndb-sub">
              {{ rel.alttitle }}
            </span>
            <span class="vndb-chip">{{ releaseType(rel) }}</span>
            <span v-if="rel.official === false" class="vndb-chip">非官方</span>
            <span v-if="rel.released" class="vndb-sub">{{ rel.released }}</span>
          </div>
          <p v-if="releaseMeta(rel)" class="vndb-line">{{ releaseMeta(rel) }}</p>
          <p v-if="rel.notes" class="vndb-line vndb-notes">{{ rel.notes }}</p>
        </li>
      </ul>
      <div v-if="releases.length > RELEASE_LIMIT" class="vndb-more">
        <n-button text size="tiny" type="primary" @click="releaseExpanded = !releaseExpanded">
          {{ releaseExpanded ? '收起' : `展开全部 ${releases.length} 个发行版本` }}
        </n-button>
      </div>
    </section>

    <section v-if="show('characters') && characters.length" class="vndb-block">
      <h3 class="vndb-block-title">
        角色 <span class="vndb-count">{{ characters.length }}</span>
      </h3>
      <ul class="vndb-chars">
        <li v-for="ch in characters" :key="ch.id" class="vndb-char">
          <div class="vndb-char-avatar">
            <img
              v-if="ch.image?.url"
              :src="ch.image.url"
              :alt="ch.name"
              loading="lazy"
              referrerpolicy="no-referrer"
            />
            <span v-else class="i-lucide-user-round" aria-hidden="true" />
          </div>
          <div class="vndb-char-body">
            <div class="vndb-row-head">
              <span class="vndb-char-name">{{ ch.name }}</span>
              <span v-if="ch.original" class="vndb-sub">{{ ch.original }}</span>
              <span v-if="roleLabel(ch)" class="vndb-chip">{{ roleLabel(ch) }}</span>
            </div>
            <p v-if="charMeta(ch)" class="vndb-line">{{ charMeta(ch) }}</p>
            <p v-if="charTraits(ch)" class="vndb-line vndb-traits">{{ charTraits(ch) }}</p>
          </div>
        </li>
      </ul>
    </section>

    <section v-if="show('staff') && staffGroups.length" class="vndb-block">
      <h3 class="vndb-block-title">制作人员</h3>
      <dl class="vndb-staff">
        <template v-for="group in staffGroups" :key="group.role">
          <dt>{{ roleName(group.role) }}</dt>
          <dd>{{ group.names.join(' / ') }}</dd>
        </template>
      </dl>
    </section>

    <section v-if="show('relations') && vn.relations?.length" class="vndb-block">
      <h3 class="vndb-block-title">
        关联作品 <span class="vndb-count">{{ vn.relations.length }}</span>
      </h3>
      <ul class="vndb-relations">
        <li v-for="rel in vn.relations" :key="rel.id">
          <n-button text size="tiny" class="vndb-rel-btn" @click="emit('open', rel.id)">
            <span class="vndb-chip">{{ relationLabel(rel.relation) }}</span>
            <span class="vndb-rel-title">{{ rel.title }}</span>
            <span v-if="rel.alttitle" class="vndb-sub">{{ rel.alttitle }}</span>
          </n-button>
        </li>
      </ul>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NButton } from 'naive-ui'
import type { VndbCharacter, VndbRelease, VndbStaff, VndbVn } from '../../services/metaService'

const props = withDefaults(
  defineProps<{
    vn: VndbVn
    releases?: VndbRelease[]
    characters?: VndbCharacter[]
    /** 只渲染指定区块（2026-12-19 work 改版：角色放主栏、发行/制作/关联放左窄栏）；
       不传 = 全部渲染（兼容旧调用） */
    sections?: Array<'releases' | 'characters' | 'staff' | 'relations'>
  }>(),
  { releases: () => [], characters: () => [], sections: undefined },
)

const emit = defineEmits<{ open: [id: string] }>()

function show(name: 'releases' | 'characters' | 'staff' | 'relations'): boolean {
  if (!props.sections) return true
  return props.sections.includes(name)
}

const releases = computed(() => props.releases ?? [])
const characters = computed(() => props.characters ?? [])
const RELEASE_LIMIT = 8
const releaseExpanded = ref(false)
const visibleReleases = computed(() =>
  releaseExpanded.value ? releases.value : releases.value.slice(0, RELEASE_LIMIT),
)

const PLATFORM_LABELS: Record<string, string> = {
  win: 'Windows',
  lin: 'Linux',
  mac: 'macOS',
  ios: 'iOS',
  and: 'Android',
  psp: 'PSP',
  ps2: 'PS2',
  ps3: 'PS3',
  ps4: 'PS4',
  ps5: 'PS5',
  psv: 'PS Vita',
  swi: 'Switch',
  web: '网页',
  dvd: 'DVD',
  dlsite: 'DLsite',
  steam: 'Steam',
}

const LANG_LABELS: Record<string, string> = {
  ja: '日语',
  en: '英语',
  'zh-hans': '简体中文',
  'zh-hant': '繁体中文',
  ko: '韩语',
  ru: '俄语',
  es: '西班牙语',
  fr: '法语',
  de: '德语',
  it: '意大利语',
}

const MEDIUM_LABELS: Record<string, string> = {
  cd: 'CD',
  dvd: 'DVD',
  bluray: 'BD',
  cart: '卡带',
  floppy: '软盘',
  internet: '下载',
  dd: '数字发行',
  memorycard: '记忆卡',
  other: '其它',
}

const VOICED_LABELS: Record<number, string> = {
  1: '无语音',
  2: '仅 H 场景有语音',
  3: '部分语音',
  4: '全语音',
}

const ROLE_LABELS: Record<string, string> = {
  director: '导演',
  scenario: '剧本',
  artist: '原画',
  chara: '角色设计',
  charadesign: '角色设计',
  music: '音乐',
  vocals: '主题曲演唱',
  songs: '歌曲',
  art: '美术',
  staff: '制作',
  qa: '质检',
  translator: '翻译',
  editor: '编辑',
  producer: '制作人',
  animator: '动画',
}

const RELATION_LABELS: Record<string, string> = {
  pre: '前作',
  seq: '续作',
  alt: '另一个版本',
  ser: '同一系列',
  side: '外传',
  par: '共同角色',
  fan: '粉丝盘',
  orig: '原作',
  share: '同世界观',
  char: '共享角色',
  semi: '半续作',
  uno: '非官方',
  tech: '同引擎',
  set: '同一设定',
}

const CHAR_ROLE_LABELS: Record<string, string> = {
  main: '主角',
  primary: '主要角色',
  side: '配角',
  appears: '客串',
}

const RANK_LABELS: Record<string, string> = {
  complete: '完整版',
  partial: '部分版',
  trial: '体验版',
}

function labelOf(map: Record<string, string>, key?: string | null): string {
  if (!key) return ''
  return map[key] ?? key
}

function releaseType(rel: VndbRelease): string {
  const linked = rel.vns?.find((item) => item.id === props.vn.id)
  const rtype = linked?.rtype || rel.vns?.[0]?.rtype
  return labelOf(RANK_LABELS, rtype) || '发行版'
}

function releaseMeta(rel: VndbRelease): string {
  const parts: string[] = []
  const platforms = (rel.platforms ?? []).map((p) => labelOf(PLATFORM_LABELS, p)).filter(Boolean)
  if (platforms.length) parts.push(`平台：${platforms.join(' / ')}`)
  const langs = (rel.languages ?? [])
    .map((item) => labelOf(LANG_LABELS, item.lang) || item.lang)
    .filter(Boolean)
  if (langs.length) parts.push(`语言：${langs.join(' / ')}`)
  const media = (rel.media ?? [])
    .map((item) => `${labelOf(MEDIUM_LABELS, item.medium)}${item.qty > 1 ? ` ×${item.qty}` : ''}`)
    .filter(Boolean)
  if (media.length) parts.push(`媒体：${media.join(' + ')}`)
  const devs = (rel.producers ?? []).filter((p) => p.developer).map((p) => p.name)
  const pubs = (rel.producers ?? []).filter((p) => p.publisher).map((p) => p.name)
  if (devs.length) parts.push(`开发：${devs.join(' / ')}`)
  if (pubs.length) parts.push(`发行：${pubs.join(' / ')}`)
  if (typeof rel.minage === 'number') parts.push(`年龄分级：${rel.minage}+`)
  if (typeof rel.voiced === 'number') parts.push(labelOf(VOICED_LABELS, String(rel.voiced)))
  if (rel.engine) parts.push(`引擎：${rel.engine}`)
  if (Array.isArray(rel.resolution) && rel.resolution.length === 2) {
    parts.push(`分辨率：${rel.resolution[0]}×${rel.resolution[1]}`)
  }
  return parts.join(' · ')
}

function roleLabel(ch: VndbCharacter): string {
  const linked = ch.vns?.find((item) => item.id === props.vn.id) ?? ch.vns?.[0]
  return CHAR_ROLE_LABELS[linked?.role ?? ''] ?? linked?.role ?? ''
}

function charMeta(ch: VndbCharacter): string {
  const parts: string[] = []
  if (typeof ch.age === 'number') parts.push(`${ch.age} 岁`)
  if (typeof ch.height === 'number') parts.push(`${ch.height} cm`)
  if (ch.blood_type) parts.push(`血型 ${ch.blood_type.toUpperCase()}`)
  if (ch.sex?.length) parts.push(`性别 ${ch.sex[0]}`)
  return parts.join(' · ')
}

function charTraits(ch: VndbCharacter): string {
  return (ch.traits ?? [])
    .filter((t) => t.spoiler === 0 && !t.lie)
    .map((t) => t.name)
    .filter(Boolean)
    .slice(0, 12)
    .join(' / ')
}

const staffGroups = computed(() => {
  const staff: VndbStaff[] = props.vn.staff ?? []
  const groups = new Map<string, string[]>()
  for (const member of staff) {
    const role = member.role || 'other'
    const name = member.original && member.original !== member.name
      ? `${member.name}（${member.original}）`
      : member.name
    if (!name) continue
    const names = groups.get(role) ?? []
    if (!names.includes(name)) names.push(name)
    groups.set(role, names)
  }
  return Array.from(groups.entries()).map(([role, names]) => ({ role, names }))
})

function roleName(role: string): string {
  return ROLE_LABELS[role] ?? role
}

function relationLabel(relation: string): string {
  return RELATION_LABELS[relation] ?? relation
}
</script>

<style scoped>
.vndb-extra {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.vndb-block {
  /* 2026-12-19 work 改版：区块本身不再套第二层卡片（外层已有卡片），只做标题 + 内容 */
  min-width: 0;
}

.vndb-block-title {
  margin: 0 0 12px;
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text-primary);
}

.vndb-count {
  margin-left: 4px;
  font-size: 11px;
  font-weight: 400;
  color: var(--color-text-tertiary);
}

.vndb-list,
.vndb-chars,
.vndb-relations {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.vndb-release {
  padding-bottom: 8px;
  border-bottom: 1px solid var(--color-border-light, var(--color-border));
}

.vndb-release:last-child {
  padding-bottom: 0;
  border-bottom: none;
}

.vndb-row-head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.vndb-release-title,
.vndb-char-name,
.vndb-rel-title {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text-primary);
}

.vndb-sub {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.vndb-chip {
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

.vndb-line {
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  word-break: break-word;
}

.vndb-notes {
  color: var(--color-text-tertiary);
}

.vndb-notes {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
}

.vndb-more {
  margin-top: 8px;
  display: flex;
  justify-content: center;
}

.vndb-traits {
  color: var(--color-text-tertiary);
}

.vndb-chars {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 10px;
}

.vndb-char {
  display: flex;
  gap: 10px;
  padding: 10px;
  border: 1px solid var(--color-border);
  border-radius: 12px;
  background: color-mix(in srgb, var(--color-bg-secondary) 55%, transparent);
}

.vndb-char-avatar {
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

.vndb-char-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.vndb-char-body {
  min-width: 0;
}

.vndb-staff {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 4px 12px;
  margin: 0;
  font-size: 12px;
}

.vndb-staff dt {
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.vndb-staff dd {
  margin: 0;
  color: var(--color-text-secondary);
}

.vndb-rel-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  justify-content: flex-start;
  height: auto;
  padding: 2px 0;
  max-width: 100%;
}
</style>
