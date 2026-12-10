<script setup lang="ts">
// The instance is single-user and has no username. Password managers still need one to
// associate a saved credential with the page, so every form that asks for the password
// carries this hidden, read-only constant. It stays in the DOM (not display:none) so
// managers and browsers detect it.
const props = withDefaults(defineProps<{ id?: string }>(), { id: 'username' })
</script>

<template>
  <input
    :id="props.id"
    class="visually-hidden"
    type="text"
    name="username"
    value="e-drive"
    autocomplete="username"
    readonly
    tabindex="-1"
    aria-hidden="true"
  />
</template>
