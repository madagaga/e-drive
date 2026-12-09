<script setup lang="ts">
import SessionsSection from './SessionsSection.vue'
import TabHeader from './TabHeader.vue'
</script>

<template>
  <TabHeader title="Sessions & devices" description="Browsers and apps currently signed in." />
  <SessionsSection :refresh-key="0" />
</template>
