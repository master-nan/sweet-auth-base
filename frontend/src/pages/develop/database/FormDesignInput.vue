<template>
  <span v-if="scene === 'detail'" class="preview-text">{{ model ?? '—' }}</span>
  <q-toggle
    v-else-if="type === 'boolean'"
    :aria-label="field.field_name"
    :disable="locked"
    :model-value="model === 'true'"
    @update:model-value="model = String($event)"
  />
  <q-select
    v-else-if="type === 'select' || type === 'cascader'"
    dense
    outlined
    hide-bottom-space
    :aria-label="field.field_name"
    :readonly="locked"
    :options="options"
    v-model="model"
  />
  <q-input
    v-else
    dense
    outlined
    hide-bottom-space
    :type="inputType"
    :aria-label="field.field_name"
    :readonly="locked"
    :rows="2"
    v-model="model"
  />
</template>
<script setup lang="ts">
import { computed } from 'vue'
import type { TableField } from '@/api/services/sys-table'
import { getFieldControlType } from '@/utils/field-metadata'
import { fieldAccess, type FieldScene } from '@/utils/field-layout'
const props = defineProps<{ field: TableField; scene: FieldScene }>()
const model = defineModel<string | undefined>()
const type = computed(() => getFieldControlType(props.field))
const locked = computed(() => fieldAccess(props.field, props.scene) === 'readonly')
const options = computed(() => [1, 2].map((n) => props.field.field_name + ' ' + n))
const inputType = computed(() => {
  switch (type.value) {
    case 'number':
    case 'date':
    case 'time':
    case 'textarea':
      return type.value
    case 'datetime':
      return 'datetime-local'
    default:
      return 'text'
  }
})
</script>
