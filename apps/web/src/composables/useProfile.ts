import { computed, readonly, ref } from 'vue'
import { getProfile, updateProfile, type Profile } from '../api/settings'
import { avatarInitial } from '../lib/settings'

// The profile of the account (display name, credential dates), shared by the avatar and the Settings tabs.
const profile = ref<Profile | null>(null)

export async function loadProfile(): Promise<void> {
  try {
    profile.value = await getProfile()
  } catch {
    // The avatar falls back to the default letter.
  }
}

export async function saveDisplayName(name: string): Promise<void> {
  profile.value = await updateProfile(name)
}

export function clearProfile(): void {
  profile.value = null
}

export function useProfile() {
  return {
    profile: readonly(profile),
    displayName: computed(() => profile.value?.display_name ?? ''),
    initial: computed(() => avatarInitial(profile.value?.display_name ?? '')),
    loadProfile,
    saveDisplayName,
  }
}
