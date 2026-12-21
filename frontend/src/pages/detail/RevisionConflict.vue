<template>
  <q-dialog ref="dialogRef" @hide="onDialogHide">
    <q-card class="revision-dialog">
      <q-card-section class="row items-center no-wrap q-gutter-x-sm">
        <q-icon name="sync_problem" size="24px" color="warning" />
        <strong class="text-subtitle1 text-weight-bold">{{ t('revision.title') }}</strong>
        <q-space />
        <q-btn
          flat
          round
          dense
          icon="close"
          :aria-label="t('revision.keep')"
          @click="onDialogCancel"
        />
      </q-card-section>
      <q-separator />
      <q-card-section class="revision-body">
        <p>{{ t('revision.description') }}</p>
        <q-markup-table v-if="rows.length" flat bordered dense wrap-cells class="revision-diff">
          <thead>
            <tr>
              <th v-for="label in ['field', 'before', 'draft', 'latest']" :key="label">
                {{ t('revision.' + label) }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, i) in rows" :key="i">
              <td>{{ row.field }}</td>
              <td>{{ row.before }}</td>
              <td :class="{ overlap: row.overlap }">{{ row.draft }}</td>
              <td :class="{ overlap: row.overlap }">{{ row.latest }}</td>
            </tr>
          </tbody>
        </q-markup-table>
        <p v-else class="text-grey-7">{{ t('revision.unavailable') }}</p>
      </q-card-section>
      <q-separator />
      <q-card-actions align="right" class="q-pa-md">
        <q-btn
          flat
          color="negative"
          icon="refresh"
          :label="t('revision.reload')"
          @click="onDialogOK()"
        />
        <q-btn unelevated color="primary" :label="t('revision.keep')" @click="onDialogCancel" />
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>

<script setup lang="ts">
import { useDialogPluginComponent } from 'quasar'
import { useI18n } from 'vue-i18n'
import type { RevisionRow } from './revision'

defineProps<{ rows: RevisionRow[] }>()
defineEmits([...useDialogPluginComponent.emits])
const { dialogRef, onDialogHide, onDialogOK, onDialogCancel } = useDialogPluginComponent()
const { t } = useI18n()
</script>

<style scoped lang="scss">
.revision-dialog {
  width: min(760px, 94vw);
  max-width: 94vw;
  color: var(--app-text-strong);
  display: flex;
  flex-direction: column;
}
.revision-body {
  overflow: auto;
  min-height: 0;
}
.revision-diff {
  :deep(table) {
    table-layout: fixed;
  }
  th,
  td {
    padding: 10px 12px;
    text-align: left;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }
  th {
    background: var(--app-surface-muted);
    color: var(--app-text-muted);
  }
  td:first-child {
    font-weight: 600;
  }
  .overlap {
    background: rgba(242, 168, 44, 0.12);
    font-weight: 600;
  }
  @media (max-width: 520px) {
    th,
    td {
      padding: 8px 5px;
    }
    th:first-child {
      width: 32%;
    }
  }
}
</style>
