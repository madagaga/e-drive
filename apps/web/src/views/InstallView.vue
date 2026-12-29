<script setup lang="ts">
import { onBeforeUnmount } from 'vue'
import { ANDROID_APK_URL, getAndroidApp } from '../api/app'
import Icon from '../components/Icon.vue'
import { useLoader } from '../composables/useLoader'
import { t } from '../i18n/install'
import { formatSize } from '../lib/format'

// The public page a phone opens to get the app: it has no session, so only the public metadata is used.
const ctrl = new AbortController()
const { data, loading, error, reload } = useLoader(() => getAndroidApp(ctrl.signal))
onBeforeUnmount(() => ctrl.abort())
</script>

<template>
  <main class="install">
    <div class="card">
      <span class="logo" aria-hidden="true"><Icon name="logo" :size="36" /></span>
      <h1>{{ t('page.title') }}</h1>

      <div v-if="error" class="alert alert-error" role="alert">
        <Icon name="alert" />
        <span>{{ error }}</span>
        <button type="button" class="btn" @click="reload()">{{ t('page.retry') }}</button>
      </div>
      <p v-else-if="loading && !data" class="muted" role="status">{{ t('page.loading') }}</p>

      <template v-else-if="data?.available">
        <p class="muted">{{ t('page.version', { version: data.version ?? '', size: formatSize(data.size ?? 0) }) }}</p>
        <a class="btn btn-primary download" :href="ANDROID_APK_URL" download>
          <Icon name="download" :size="18" />{{ t('page.download') }}
        </a>
        <h2>{{ t('page.stepsTitle') }}</h2>
        <ol>
          <li>{{ t('page.step1') }}</li>
          <li>{{ t('page.step2') }}</li>
          <li>{{ t('page.step3') }}</li>
        </ol>
      </template>

      <div v-else-if="data" class="alert alert-warn" role="status">
        <Icon name="alert" />
        <span>{{ t('page.unavailable') }} {{ t('page.unavailableHint') }}</span>
      </div>
    </div>
  </main>
</template>

<style scoped>
.install {
  display: flex;
  justify-content: center;
  align-items: flex-start;
  min-height: 100%;
  padding: 32px 16px;
}
.card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 16px;
  width: 100%;
  max-width: 420px;
  text-align: center;
}
.logo {
  display: grid;
  place-items: center;
  width: 72px;
  height: 72px;
  border-radius: 20px;
  background: var(--color-hero);
  color: #ffffff;
}
h1 {
  font-family: var(--font-display);
  font-size: 26px;
  font-weight: 700;
}
h2 {
  align-self: stretch;
  padding-top: 8px;
  border-top: 1px solid var(--color-border-ctl);
  font-size: 15px;
  text-align: left;
}
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 14px;
}
.download {
  align-self: stretch;
  height: 48px;
  font-size: 16px;
}
/* The global link colour must not win over the button. */
a.download,
a.download:hover {
  color: var(--color-accent-contrast);
}
ol {
  align-self: stretch;
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0;
  padding-left: 22px;
  text-align: left;
  line-height: 1.5;
}
.alert {
  align-items: center;
  text-align: left;
}
</style>
