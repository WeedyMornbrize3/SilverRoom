<!-- frontend/src/components/settings/sections/GeneralSection.vue
     设置页「通用」分组：关闭行为、语言、标签显示数量、版本。 -->
<template>
  <SettingsSection section-id="general" icon="i-lucide-sliders-horizontal" title="通用">
    <SettingsItem label="点击关闭时" :description="closeActionDescription">
      <CloseActionSelect v-model="closeAction" />
    </SettingsItem>

    <SettingsItem label="语言" description="选择界面语言">
      <LanguageSelect v-model="language" />
    </SettingsItem>

    <SettingsItem
      label="标签显示数量"
      description="作品详情里 DLsite 标签最多显示多少个（4–64）；自己添加的标签不受限制"
    >
      <TagLimitInput :model-value="appStore.tagLimit" @update:model-value="appStore.setTagLimit" />
    </SettingsItem>

    <SettingsItem label="版本" description="当前应用版本">
      <VersionInfo version="beta" />
    </SettingsItem>
  </SettingsSection>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useAppStore, CLOSE_ACTION_OPTIONS } from '../../../stores/App'
import SettingsSection from '../SettingsSection.vue'
import SettingsItem from '../SettingsItem.vue'
import CloseActionSelect from '../CloseActionSelect.vue'
import LanguageSelect from '../LanguageSelect.vue'
import TagLimitInput from '../TagLimitInput.vue'
import VersionInfo from '../VersionInfo.vue'

const appStore = useAppStore()
const closeAction = computed({
  get: () => appStore.closeAction,
  set: (value) => appStore.setCloseAction(value),
})
const closeActionDescription = computed(
  () => CLOSE_ACTION_OPTIONS.find((o) => o.value === appStore.closeAction)?.description ?? '',
)
const language = ref('zh-CN')
</script>
