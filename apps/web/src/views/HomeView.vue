<script setup lang="ts">
import { onMounted } from 'vue'
import { t } from '../i18n/drive'
import { t as ts } from '../i18n/shell'
import { allSpacesUrl } from '../router/routes'
import { navigate } from '../router/useRoute'

// "/" lands on the combined root of the Drive.
onMounted(() => navigate(allSpacesUrl(), { replace: true }))
</script>

<template>
  <section>
    <h1 class="visually-hidden">{{ ts('title.home') }}</h1>
    <p class="visually-hidden" role="status">{{ t('common.loading') }}</p>
  </section>
</template>
