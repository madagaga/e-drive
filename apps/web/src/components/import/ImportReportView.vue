<script setup lang="ts">
import type { ImportReport } from '../../api/imports'
import { durationLabel, reportLines, spaceWarning, unsupportedLines, warningLines } from '../../lib/imports'
import { t } from '../../i18n/import'
import { formatSize } from '../../lib/format'
import { importReasonText } from '../../lib/serverReasons'
import ImportTreePreview from './ImportTreePreview.vue'

defineProps<{ report: ImportReport }>()
</script>

<template>
  <div class="report">
    <ul class="lines">
      <li v-for="l in reportLines(report)" :key="l">{{ l }}</li>
    </ul>
    <p class="meta">
      {{ t(report.resumed ? 'importReport.archivesReadResumed' : 'importReport.archivesRead', { count: report.archives.length, duration: durationLabel(report.duration_seconds) }) }}
    </p>

    <p v-if="spaceWarning(report)" class="warn" role="status">{{ spaceWarning(report) }}</p>
    <dl v-if="report.destinations.length" class="dest">
      <template v-for="d in report.destinations" :key="d.space">
        <dt>{{ d.space_name }} <span class="muted">{{ d.folder }}</span></dt>
        <dd>
          {{ t(report.dry_run ? (d.free_bytes >= 0 ? 'importReport.needsFree' : 'importReport.needs') : d.free_bytes >= 0 ? 'importReport.receivedFree' : 'importReport.received', { size: formatSize(d.required_bytes), free: formatSize(Math.max(0, d.free_bytes)) }) }}
        </dd>
      </template>
    </dl>

    <ImportTreePreview v-if="report.dry_run" :report="report" />

    <template v-if="report.unsupported > 0">
      <h3>{{ t('importReport.notImported') }}</h3>
      <ul class="plain">
        <li v-for="l in unsupportedLines(report)" :key="l">{{ l }}</li>
      </ul>
    </template>

    <template v-if="report.albums.length">
      <h3>{{ t('importReport.albums') }}</h3>
      <ul class="plain">
        <li v-for="a in report.albums" :key="a.name">
          {{ t('importReport.albumPhotos', { name: a.name, count: a.imported + a.duplicates }) }}
          <span v-if="a.duplicates" class="muted">{{ t('importReport.albumAlready', { count: a.duplicates }) }}</span>
        </li>
      </ul>
    </template>

    <template v-if="report.errors > 0">
      <h3>{{ t('importReport.errors', { count: report.errors }) }}</h3>
      <ul class="plain errs">
        <li v-for="(e, i) in report.error_list" :key="i">
          <span class="mono">{{ e.path || e.archive }}</span>: {{ importReasonText(e) }}
        </li>
      </ul>
      <p v-if="report.errors_truncated || report.error_list.length < report.errors" class="muted">{{ t('importReport.errorsTruncated', { count: report.error_list.length }) }}</p>
    </template>

    <template v-if="report.warnings.length">
      <h3>{{ t('importReport.notes') }}</h3>
      <ul class="plain">
        <li v-for="w in warningLines(report)" :key="w">{{ w }}</li>
      </ul>
    </template>
    <p v-if="report.archives_deleted.length" class="muted">{{ t('importReport.archivesDeleted', { list: report.archives_deleted.join(', ') }) }}</p>
  </div>
</template>

<style scoped>
.report {
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 13px;
}
.lines,
.plain {
  display: flex;
  flex-direction: column;
  gap: 3px;
  margin: 0;
  padding-left: 18px;
}
.lines {
  font-weight: 600;
}
.plain {
  font-weight: 400;
}
h3 {
  margin: 6px 0 0;
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: var(--color-text-muted);
}
.meta,
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 12px;
}
.warn {
  margin: 0;
  color: var(--color-warn-text);
  font-weight: 600;
}
.dest {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 4px 16px;
  margin: 0;
}
.dest dd {
  margin: 0;
}
.mono {
  font-family: var(--font-mono);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.errs {
  color: var(--color-danger-text);
}
</style>
