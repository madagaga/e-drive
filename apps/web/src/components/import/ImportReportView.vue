<script setup lang="ts">
import type { ImportReport } from '../../api/imports'
import { durationLabel, reportLines, spaceWarning, unsupportedLines } from '../../lib/imports'
import { formatSize } from '../../lib/format'
import ImportTreePreview from './ImportTreePreview.vue'

defineProps<{ report: ImportReport }>()
</script>

<template>
  <div class="report">
    <ul class="lines">
      <li v-for="l in reportLines(report)" :key="l">{{ l }}</li>
    </ul>
    <p class="meta">
      {{ report.archives.length }} {{ report.archives.length === 1 ? 'archive' : 'archives' }} read in {{ durationLabel(report.duration_seconds) }}<template v-if="report.resumed"> (resumed)</template>.
    </p>

    <p v-if="spaceWarning(report)" class="warn" role="status">{{ spaceWarning(report) }}</p>
    <dl v-if="report.destinations.length" class="dest">
      <template v-for="d in report.destinations" :key="d.space">
        <dt>{{ d.space_name }} <span class="muted">{{ d.folder }}</span></dt>
        <dd>
          {{ report.dry_run ? 'needs' : 'received' }} {{ formatSize(d.required_bytes) }}<template v-if="d.free_bytes >= 0">, {{ formatSize(d.free_bytes) }} free</template>
        </dd>
      </template>
    </dl>

    <ImportTreePreview v-if="report.dry_run" :report="report" />

    <template v-if="report.unsupported > 0">
      <h4>Not imported</h4>
      <ul class="plain">
        <li v-for="l in unsupportedLines(report)" :key="l">{{ l }}</li>
      </ul>
    </template>

    <template v-if="report.albums.length">
      <h4>Albums</h4>
      <ul class="plain">
        <li v-for="a in report.albums" :key="a.name">
          {{ a.name }}: {{ a.imported + a.duplicates }} {{ a.imported + a.duplicates === 1 ? 'photo' : 'photos' }}
          <span v-if="a.duplicates" class="muted">({{ a.duplicates }} already there)</span>
        </li>
      </ul>
    </template>

    <template v-if="report.errors > 0">
      <h4>Errors ({{ report.errors }})</h4>
      <ul class="plain errs">
        <li v-for="(e, i) in report.error_list" :key="i">
          <span class="mono">{{ e.path || e.archive }}</span>: {{ e.reason }}
        </li>
      </ul>
      <p v-if="report.errors_truncated || report.error_list.length < report.errors" class="muted">Only the first {{ report.error_list.length }} are listed here; download the report for them.</p>
    </template>

    <template v-if="report.warnings.length">
      <h4>Notes</h4>
      <ul class="plain">
        <li v-for="w in report.warnings" :key="w">{{ w }}</li>
      </ul>
    </template>
    <p v-if="report.archives_deleted.length" class="muted">Archives deleted: {{ report.archives_deleted.join(', ') }}.</p>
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
h4 {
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
