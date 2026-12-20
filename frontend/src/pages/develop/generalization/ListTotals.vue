<template>
  <tr v-if="totals.length && rows.length" class="page-totals">
    <td :colspan="visible.length + Number(!!selection)">
      <div class="row items-center q-gutter-x-lg">
        <strong>{{ t('listStudio.pageTotal') }}</strong>
        <span v-for="item in totals" :key="item.code">
          {{ item.label }} · {{ t('listStudio.' + item.summary) }} <b>{{ item.result }}</b>
        </span>
      </div>
    </td>
  </tr>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import type { QTableProps } from 'quasar'
import { useI18n } from 'vue-i18n'
import type { ListView } from '@/api/services/sys-table'
import { pageTotals } from './list-view'
const props = defineProps<{
  view: ListView
  columns: NonNullable<QTableProps['columns']>
  visible: string[]
  rows: Record<string, unknown>[]
  selection?: boolean
}>()
const { t } = useI18n()
const totals = computed(() => pageTotals(props.view, props.columns, props.visible, props.rows))
</script>
<style scoped lang="scss">
.page-totals td {
  background: var(--app-surface-muted);
  font-variant-numeric: tabular-nums;
  color: var(--app-text-muted);
}
.page-totals b {
  color: var(--app-text-strong);
  margin-inline-start: 6px;
}
</style>
