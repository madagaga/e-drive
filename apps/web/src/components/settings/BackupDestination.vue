<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import {
  acceptBackupHostKey,
  createBackupKey,
  putBackupConfig,
  testBackupDestination,
  type BackupConfig,
  type BackupOverview,
  type BackupTestResult,
} from '../../api/backup'
import { describeError } from '../../api/client'
import { pushToast } from '../../composables/useToasts'
import {
  BOUNDS,
  authorizedKeysCommand,
  formatHour,
  normalizeConfig,
  retentionSummary,
  sameConfig,
  validateBackupConfig,
} from '../../lib/backup'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'

const props = defineProps<{ overview: BackupOverview }>()
const emit = defineEmits<{ update: [o: BackupOverview]; changed: [] }>()

function clone(c: BackupConfig): BackupConfig {
  return { ...c, excluded_spaces: [...c.excluded_spaces] }
}

const draft = reactive<BackupConfig>(clone(props.overview.config))
const busy = ref(false)
const error = ref<string | null>(null)
const testing = ref(false)
const testResult = ref<BackupTestResult | null>(null)

/** The form as it would be saved: the switch is not part of it. */
function form(): BackupConfig {
  return normalizeConfig({ ...draft, enabled: props.overview.config.enabled })
}

const dirty = computed(() => !sameConfig(form(), props.overview.config))
const problem = computed(() => validateBackupConfig(form()))

// A change that comes from the server replaces the form, unless it holds unsaved edits.
watch(
  () => props.overview.config,
  (next, old) => {
    if (sameConfig({ ...draft, enabled: old.enabled }, old)) Object.assign(draft, clone(next))
  },
)

const enabled = computed(() => props.overview.config.enabled)
const rsyncOk = computed(() => props.overview.tools.rsync.found)
const sshOk = computed(() => props.overview.tools.ssh.found)
const toolsOk = computed(() => rsyncOk.value && (draft.dest !== 'ssh' || sshOk.value))
const isSSH = computed(() => draft.dest === 'ssh')
const publicKey = computed(() => props.overview.public_key)
const hostKey = computed(() => testResult.value?.host_key ?? null)

watch(() => [draft.dest, draft.host, draft.port, draft.user, draft.path], () => (testResult.value = null))

const hours = Array.from({ length: 24 }, (_, h) => h)

function included(id: string): boolean {
  return !draft.excluded_spaces.includes(id)
}

function toggleSpace(id: string, on: boolean): void {
  const rest = draft.excluded_spaces.filter((x) => x !== id)
  draft.excluded_spaces = on ? rest : [...rest, id]
}

function num(v: string | number): number {
  return typeof v === 'number' ? v : /^-?\d+$/.test(v.trim()) ? Number(v) : NaN
}

async function save(enable?: boolean): Promise<void> {
  const cfg = { ...form(), enabled: enable ?? props.overview.config.enabled }
  const p = validateBackupConfig(cfg)
  if (p) {
    error.value = p
    return
  }
  busy.value = true
  error.value = null
  try {
    emit('update', await putBackupConfig(cfg))
    pushToast(enable === undefined ? 'Backup settings saved' : enable ? 'Backup turned on' : 'Backup turned off', { kind: 'success' })
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function makeKey(): Promise<void> {
  busy.value = true
  error.value = null
  try {
    await createBackupKey()
    emit('changed')
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function copyText(text: string, what: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text)
    pushToast(`${what} copied`, { kind: 'success' })
  } catch {
    pushToast('Copy failed: select the text and copy it by hand.', { kind: 'error' })
  }
}

async function test(): Promise<void> {
  const cfg = { ...form(), enabled: false }
  const p = validateBackupConfig(cfg)
  if (p || cfg.dest === '') {
    error.value = p ?? 'Choose where to back up to.'
    return
  }
  testing.value = true
  error.value = null
  testResult.value = null
  try {
    testResult.value = await testBackupDestination(cfg)
    if (cfg.dest === 'ssh') emit('changed') // the key may have just been created
  } catch (e) {
    error.value = describeError(e)
  } finally {
    testing.value = false
  }
}

async function accept(): Promise<void> {
  const hk = hostKey.value
  if (!hk) return
  busy.value = true
  error.value = null
  try {
    await acceptBackupHostKey(draft.host.trim(), draft.port, hk.fingerprint)
    pushToast('Host key accepted', { kind: 'success' })
  } catch (e) {
    error.value = describeError(e)
    busy.value = false
    return
  }
  busy.value = false
  await test()
}
</script>

<template>
  <SettingsCard
    title="Backup to another disk or machine"
    description="Dated snapshots of the databases, the state folder and the spaces you choose, with rsync. Unchanged files take no extra room. Off by default."
  >
    <div v-if="!rsyncOk" class="alert alert-warn" role="status">
      <Icon name="alert" />
      <span>rsync is not installed on this machine, so the integrated backup cannot be turned on. The official image includes it; on another install add the rsync package (and openssh-client for a remote machine).</span>
    </div>

    <div class="row switchrow">
      <div>
        <strong>Back up automatically</strong>
        <p class="hint">Every day at {{ formatHour(overview.config.hour) }}, plus "Back up now". {{ retentionSummary(overview.config) }} are kept.</p>
      </div>
      <label class="switch">
        <input
          type="checkbox"
          role="switch"
          :checked="enabled"
          :disabled="busy || (!enabled && (!toolsOk || problem !== null || draft.dest === ''))"
          @change="save(($event.target as HTMLInputElement).checked)"
        />
        <span>{{ enabled ? 'On' : 'Off' }}</span>
      </label>
    </div>
    <p v-if="!enabled && draft.dest === ''" class="hint">Choose a destination below to be able to turn it on.</p>
    <p v-else-if="!enabled && isSSH && !overview.host_key_accepted" class="hint">Test the connection and accept the host key before turning it on.</p>

    <h3>Where to</h3>
    <div class="grid">
      <label for="bk-dest">Destination</label>
      <select id="bk-dest" v-model="draft.dest" class="input">
        <option value="">Choose…</option>
        <option value="local">A disk or share mounted on this machine</option>
        <option value="ssh">Another machine over SSH</option>
      </select>

      <template v-if="isSSH">
        <label for="bk-host">Machine</label>
        <input id="bk-host" v-model="draft.host" class="input" type="text" autocomplete="off" spellcheck="false" placeholder="nas.local" />
        <label for="bk-port">SSH port</label>
        <input id="bk-port" v-model.number="draft.port" class="input short" type="number" min="1" max="65535" />
        <label for="bk-user">User</label>
        <input id="bk-user" v-model="draft.user" class="input" type="text" autocomplete="off" spellcheck="false" placeholder="backup" />
      </template>

      <template v-if="draft.dest !== ''">
        <label for="bk-path">{{ isSSH ? 'Folder on the machine' : 'Folder' }}</label>
        <div class="field">
          <input
            id="bk-path"
            v-model="draft.path"
            class="input"
            type="text"
            autocomplete="off"
            spellcheck="false"
            :placeholder="isSSH ? '/srv/e-drive-backup' : '/backup'"
          />
          <p class="hint">
            <template v-if="isSSH">An absolute path, without spaces. e-drive creates its own folder inside it.</template>
            <template v-else>A folder of a disk mounted into the container (for example /backup). e-drive creates its own folder inside it.</template>
          </p>
        </div>
      </template>
    </div>

    <template v-if="isSSH">
      <h3>SSH key</h3>
      <template v-if="publicKey">
        <p class="hint">Add this public key to <span class="mono">~/.ssh/authorized_keys</span> of that user on the machine. The private key stays on this server.</p>
        <textarea class="input key mono" rows="3" readonly aria-label="Public key" :value="publicKey" />
        <div class="btns">
          <button type="button" class="btn" @click="copyText(publicKey, 'Public key')"><Icon name="copy" :size="16" />Copy key</button>
          <button type="button" class="btn btn-quiet" @click="copyText(authorizedKeysCommand(publicKey), 'Command')">Copy as a command</button>
        </div>
      </template>
      <template v-else>
        <p class="hint">e-drive needs its own SSH key to log in to the machine. Generate it, then add the public key to the machine.</p>
        <div class="btns">
          <button type="button" class="btn" :disabled="busy || !sshOk" @click="makeKey"><Icon name="lock" :size="16" />Generate key</button>
        </div>
        <p v-if="!sshOk" class="hint warn">ssh is not installed on this machine.</p>
      </template>
    </template>

    <template v-if="draft.dest !== ''">
      <div class="btns">
        <button type="button" class="btn" :disabled="testing || busy || !rsyncOk" @click="test">
          <Icon name="refresh" :size="16" />{{ testing ? 'Testing…' : 'Test connection' }}
        </button>
      </div>
      <div v-if="testResult" class="result" :class="testResult.ok ? 'ok' : 'bad'" role="status">
        <Icon :name="testResult.ok ? 'check' : 'alert'" :size="16" />
        <div>
          <p>{{ testResult.message }}</p>
          <template v-if="hostKey && hostKey.state !== 'trusted'">
            <dl class="fp">
              <dt>Fingerprint</dt>
              <dd class="mono">{{ hostKey.fingerprint }}</dd>
              <dt>Type</dt>
              <dd>{{ hostKey.type }}</dd>
            </dl>
            <p class="hint">Compare it with <span class="mono">ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub</span> on the machine.</p>
            <button type="button" class="btn" :class="hostKey.state === 'changed' ? 'btn-danger' : 'btn-primary'" :disabled="busy" @click="accept">
              {{ hostKey.state === 'changed' ? 'Accept the new key' : 'Accept this host key' }}
            </button>
          </template>
        </div>
      </div>
    </template>

    <h3>What to back up</h3>
    <p class="hint">The databases and the state folder (thumbnails and temporary files excluded) are always included.</p>
    <ul v-if="overview.spaces.length" class="spaces">
      <li v-for="s in overview.spaces" :key="s.id">
        <label>
          <input type="checkbox" :checked="included(s.id)" @change="toggleSpace(s.id, ($event.target as HTMLInputElement).checked)" />
          <span>{{ s.name }}</span>
          <small v-if="s.status !== 'active'">{{ s.status }}</small>
        </label>
      </li>
    </ul>
    <p v-else class="hint">There is no space yet.</p>

    <h3>Schedule and retention</h3>
    <div class="grid">
      <label for="bk-hour">Start at</label>
      <select id="bk-hour" v-model.number="draft.hour" class="input short">
        <option v-for="h in hours" :key="h" :value="h">{{ formatHour(h) }}</option>
      </select>
      <label for="bk-daily">Daily snapshots</label>
      <input id="bk-daily" :value="draft.keep_daily" class="input short" type="number" :min="BOUNDS.keep_daily.min" :max="BOUNDS.keep_daily.max" @input="draft.keep_daily = num(($event.target as HTMLInputElement).value)" />
      <label for="bk-weekly">Weekly snapshots</label>
      <input id="bk-weekly" :value="draft.keep_weekly" class="input short" type="number" :min="BOUNDS.keep_weekly.min" :max="BOUNDS.keep_weekly.max" @input="draft.keep_weekly = num(($event.target as HTMLInputElement).value)" />
      <label for="bk-monthly">Monthly snapshots</label>
      <input id="bk-monthly" :value="draft.keep_monthly" class="input short" type="number" :min="BOUNDS.keep_monthly.min" :max="BOUNDS.keep_monthly.max" @input="draft.keep_monthly = num(($event.target as HTMLInputElement).value)" />
    </div>
    <p class="hint">Old snapshots are removed only after a backup has succeeded.</p>

    <p v-if="error" class="err" role="alert">{{ error }}</p>
    <p v-else-if="dirty && problem" class="err" role="alert">{{ problem }}</p>
    <div v-if="dirty" class="btns">
      <button type="button" class="btn btn-primary" :disabled="busy || problem !== null" @click="save()">{{ busy ? 'Saving…' : 'Save settings' }}</button>
      <button type="button" class="btn btn-quiet" :disabled="busy" @click="Object.assign(draft, clone(overview.config))">Discard changes</button>
    </div>
  </SettingsCard>
</template>

<style scoped>
h3 {
  margin: 8px 0 0;
  font-size: 13px;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: var(--color-text-muted);
}
.alert {
  align-items: center;
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.switchrow {
  padding-bottom: 8px;
  border-bottom: 1px solid var(--color-border-subtle);
}
.switchrow strong {
  font-size: 14px;
}
.hint {
  margin: 2px 0 0;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
}
.hint.warn {
  color: var(--color-warn-text);
}
.mono {
  font-family: var(--font-mono);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.switch {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 70px;
  font-size: 13px;
}
.switch input {
  width: 18px;
  height: 18px;
  accent-color: var(--color-accent);
}
.grid {
  display: grid;
  grid-template-columns: 160px minmax(0, 1fr);
  gap: 10px 16px;
  align-items: start;
  font-size: 13px;
}
.grid > label {
  padding-top: 8px;
}
.grid .input {
  height: 36px;
}
.grid .short {
  width: 120px;
}
.field {
  display: flex;
  flex-direction: column;
}
.key {
  height: auto !important;
  resize: none;
}
.btns {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.result {
  display: flex;
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--radius);
  font-size: 13px;
}
.result p {
  margin: 0;
}
.result.ok {
  background: var(--color-ok-soft);
  color: var(--color-ok-text);
}
.result.bad {
  background: var(--color-warn-soft);
  color: var(--color-warn-text);
}
.fp {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 4px 12px;
  margin: 8px 0;
}
.fp dt {
  font-weight: 600;
}
.fp dd {
  margin: 0;
}
.spaces {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.spaces label {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.spaces input {
  width: 16px;
  height: 16px;
  accent-color: var(--color-accent);
}
.spaces small {
  color: var(--color-warn-text);
}
.err {
  margin: 0;
  color: var(--color-danger-text);
  font-size: 12px;
}
@media (max-width: 560px) {
  .grid {
    grid-template-columns: 1fr;
  }
  .grid > label {
    padding-top: 0;
  }
}
</style>
