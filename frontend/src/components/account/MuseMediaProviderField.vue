<template>
  <div>
    <label class="input-label" :for="id">{{ t('admin.accounts.mediaProvider.title') }}</label>
    <select :id="id" class="input" :value="modelValue" data-testid="media-provider" @change="onChange">
      <option value="grok">{{ t('admin.accounts.mediaProvider.grok') }}</option>
      <option value="muse">{{ t('admin.accounts.mediaProvider.muse') }}</option>
      <option value="muse-relay">{{ t('admin.accounts.mediaProvider.museRelay') }}</option>
    </select>
    <p v-if="modelValue === 'muse'" class="input-hint">{{ t('admin.accounts.mediaProvider.hint') }}</p>
    <p v-else-if="modelValue === 'muse-relay'" class="input-hint">{{ t('admin.accounts.mediaProvider.relayHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

withDefaults(defineProps<{ modelValue: 'grok' | 'muse' | 'muse-relay'; id?: string }>(), { id: 'media-provider' })
const emit = defineEmits<{ 'update:modelValue': [value: 'grok' | 'muse' | 'muse-relay'] }>()
const { t } = useI18n()

function onChange(event: Event) {
  const provider = (event.target as HTMLSelectElement).value
  emit('update:modelValue', provider === 'muse' || provider === 'muse-relay' ? provider : 'grok')
}
</script>
