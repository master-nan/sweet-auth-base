<template>
  <div class="handler-picker">
    <q-btn-toggle
      flat
      dense
      no-caps
      spread
      toggle-color="primary"
      :model-value="kind"
      :options="kinds.map((value) => ({ value, label: t('tasks.' + value), icon: icons[value] }))"
      @update:model-value="changeKind"
    />
    <q-select
      :key="kind"
      outlined
      dense
      use-input
      hide-bottom-space
      :model-value="null"
      :input-debounce="260"
      :label="t('tasks.lookup') + ' · ' + t('tasks.' + kind)"
      :options="options"
      :disable="handlers.length >= 64"
      @filter="search"
      @update:model-value="add"
    >
      <template #prepend><q-icon name="search" size="18px" /></template>
      <template #no-option
        ><q-item
          ><q-item-section>{{
            t(failed ? 'tasks.lookupFailed' : 'tasks.none')
          }}</q-item-section></q-item
        ></template
      >
      <template #option="{ itemProps, opt }">
        <q-item v-bind="itemProps">
          <q-item-section>{{ opt.label }}</q-item-section>
          <q-item-section side>{{ opt.code || '#' + opt.id }}</q-item-section>
        </q-item>
      </template>
    </q-select>
    <div v-if="handlers.length" class="selected">
      <q-chip
        v-for="h in handlers"
        :key="h.kind + h.id"
        :icon="icons[h.kind]"
        square
        outline
        color="primary"
        removable
        @remove="
          emit(
            'change',
            handlers.filter((item) => item !== h),
          )
        "
      >
        <span class="ellipsis">{{ h.label }}</span>
        <q-tooltip>{{ t('tasks.' + h.kind) }} · {{ h.label }} #{{ h.id }}</q-tooltip>
      </q-chip>
    </div>
    <div v-else class="text-caption">{{ t('tasks.everyone') }}</div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSysUserApi } from '@/api/services/sys-user'
import { useRoleApi } from '@/api/services/sys-role'
import { queryOrganizationOptions } from '@/api/services/org'
import type { DocumentHandler, HandlerKind } from '@/api/services/sys-table'

const { t } = useI18n()
const props = defineProps<{ handlers: DocumentHandler[] }>()
const emit = defineEmits<{ change: [handlers: DocumentHandler[]] }>()
const kinds: HandlerKind[] = ['user', 'role', 'department']
const icons = { user: 'person_outline', role: 'badge', department: 'account_tree' }
const kind = ref<HandlerKind>('user')
type Option = DocumentHandler & { code?: string }
const options = ref<Option[]>([])
const failed = ref(false)
function changeKind(value: HandlerKind) {
  options.value = []
  failed.value = false
  kind.value = value
}
function add(h: DocumentHandler) {
  if (h.kind !== kind.value || selected(h)) return
  emit('change', [...props.handlers, { kind: h.kind, id: h.id, label: h.label }])
}
function selected(h: DocumentHandler) {
  return props.handlers.some((item) => item.kind === h.kind && item.id === h.id)
}
async function lookup(type: HandlerKind, keyword: string): Promise<Option[]> {
  const query = { page: 1, num: 40, expressions: [], quick_query: { keyword } }
  if (type === 'department') {
    const { items } = await queryOrganizationOptions('org_unit', {
      page: 1,
      num: 40,
      keyword,
      only_effective: true,
      unit_type: 'department',
    })
    return items
      .filter((o) => !o.disabled)
      .map((o) => ({ kind: type, id: o.value, label: o.name, code: o.code }))
  }
  if (type === 'user') {
    const res = await useSysUserApi().queryUser(query)
    if (!res.success) throw new Error(res.message)
    return res.data
      .filter((u) => u.state !== false)
      .map((u) => ({ kind: type, id: u.id, label: u.user_name }))
  }
  const res = await useRoleApi().queryRole(query, true)
  if (!res.success) throw new Error(res.message)
  return res.data
    .filter((r) => r.state !== false)
    .map((r) => ({ kind: type, id: r.id, label: r.name }))
}
async function search(keyword: string, update: (fn: () => void) => void) {
  const type = kind.value
  try {
    const result = await lookup(type, keyword.trim())
    update(() => {
      if (kind.value === type) {
        failed.value = false
        options.value = result.filter((o) => !selected(o))
      }
    })
  } catch {
    update(() => {
      if (kind.value === type) {
        failed.value = true
        options.value = []
      }
    })
  }
}
</script>
<style scoped lang="scss">
.handler-picker {
  display: grid;
  gap: 12px;
  grid-template-columns: minmax(0, 1fr);
}
.q-btn-toggle {
  background: var(--app-surface-muted);
  padding: 3px;
  border-radius: 4px;
}
.q-btn-toggle :deep(.q-icon) {
  font-size: 17px;
}
.q-btn-toggle :deep(.text-primary) {
  background: var(--app-surface);
  box-shadow: 0 1px 3px #0001;
}
.selected {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.q-chip {
  max-width: 100%;
  margin: 0;
  font-size: 13px;
}
.text-caption {
  color: var(--app-text-muted);
}
</style>
