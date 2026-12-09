<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { describeError } from '../../api/client'
import { useProfile } from '../../composables/useProfile'
import { useSpaces } from '../../composables/useSpaces'
import { pushToast } from '../../composables/useToasts'
import { avatarInitial } from '../../lib/settings'
import { driveUrl } from '../../router/routes'
import { useRoute } from '../../router/useRoute'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'
import TabHeader from './TabHeader.vue'

const MAX_NAME = 60

const { profile, displayName, saveDisplayName, loadProfile } = useProfile()
const { spaces, loaded } = useSpaces()
const { onLinkClick } = useRoute()

const name = ref(displayName.value)
const busy = ref(false)
const error = ref<string | null>(null)

if (profile.value === null) void loadProfile()
watch(displayName, (v) => {
  if (!busy.value) name.value = v
})

const dirty = computed(() => name.value.trim() !== displayName.value)
const tooLong = computed(() => Array.from(name.value.trim()).length > MAX_NAME)
const preview = computed(() => avatarInitial(name.value))

async function save(): Promise<void> {
  if (!dirty.value || tooLong.value || busy.value) return
  busy.value = true
  error.value = null
  try {
    await saveDisplayName(name.value.trim())
    pushToast('Name saved', { kind: 'success' })
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

function stateOf(s: { status: string; read_only: boolean }): string | null {
  if (s.status === 'offline') return 'Offline'
  if (s.status === 'suspended') return 'Suspended'
  if (s.read_only) return 'Read-only'
  return null
}
</script>

<template>
  <TabHeader title="Account" description="Your name and the spaces you own." />

  <SettingsCard title="Profile" description="This instance has a single owner. Your name only appears in this app.">
    <form class="profile" novalidate @submit.prevent="save">
      <span class="avatar" aria-hidden="true">{{ preview }}</span>
      <div class="field grow">
        <label for="display-name">Display name</label>
        <input
          id="display-name"
          v-model="name"
          class="input"
          :class="{ 'is-invalid': tooLong }"
          type="text"
          autocomplete="name"
          :maxlength="MAX_NAME * 2"
          placeholder="Your name"
        />
        <small v-if="tooLong" class="err">At most {{ MAX_NAME }} characters.</small>
      </div>
      <button type="submit" class="btn btn-primary" :disabled="!dirty || tooLong || busy">{{ busy ? 'Saving…' : 'Save' }}</button>
    </form>
    <div v-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ error }}</span>
    </div>
  </SettingsCard>

  <SettingsCard title="Your spaces" description="The folders you have added. Manage them in Instance, Spaces.">
    <ul v-if="spaces.length > 0" class="spaces" aria-label="Spaces">
      <li v-for="s in spaces" :key="s.id">
        <Icon name="folder" />
        <a :href="driveUrl(s.id)" @click="onLinkClick($event, driveUrl(s.id))">{{ s.name }}</a>
        <span v-if="stateOf(s)" class="tag" :class="{ warn: s.status !== 'active' }">{{ stateOf(s) }}</span>
      </li>
    </ul>
    <p v-else-if="loaded" class="muted">You have not added a space yet.</p>
  </SettingsCard>
</template>

<style scoped>
.profile {
  display: flex;
  align-items: flex-end;
  gap: 14px;
}
.avatar {
  display: grid;
  flex: none;
  place-items: center;
  width: 48px;
  height: 48px;
  border-radius: 50%;
  background: var(--color-accent);
  color: #ffffff;
  font-size: 20px;
  font-weight: 600;
}
.grow {
  flex: 1;
  min-width: 0;
}
.err {
  color: var(--color-danger-text);
}
.spaces {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
}
.spaces li {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}
.spaces li:last-child {
  border-bottom: none;
}
.tag {
  margin-left: auto;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--color-surface-2);
  color: var(--color-text-muted);
  font-size: 11px;
  font-weight: 600;
}
.tag.warn {
  background: var(--color-warn-soft);
  color: var(--color-warn-text);
}
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
</style>
