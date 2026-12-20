<template>
  <div class="row no-wrap" :class="compact ? '' : 'q-gutter-x-sm q-my-sm'">
    <q-btn
      v-for="d in [-1, 1]"
      :key="d"
      dense
      :flat="compact"
      :outline="!compact"
      :round="compact"
      :class="compact ? '' : 'col'"
      :size="compact ? 'sm' : '12px'"
      :disable="position + d < 0 || position + d >= count"
      :icon="d < 0 ? 'arrow_upward' : 'arrow_downward'"
      :label="compact ? '' : name(d)"
      :aria-label="name(d)"
      @click="emit('move', d)"
      ><q-tooltip v-if="compact">{{ name(d) }}</q-tooltip></q-btn
    >
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
defineProps<{ compact?: boolean; position: number; count: number }>()
const emit = defineEmits<{ move: [delta: number] }>()
const { t } = useI18n()
const name = (d: number) => t(d < 0 ? 'studio.before' : 'studio.after')
</script>
