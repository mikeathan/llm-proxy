<script setup lang="ts">
import { computed, onMounted } from 'vue'
import BaseButton from '../common/buttons/BaseButton.vue'
import FactList from '../common/display/FactList.vue'
import FactRow from '../common/display/FactRow.vue'
import StatusTag from '../common/display/StatusTag.vue'
import Callout from '../common/feedback/Callout.vue'
import Panel from '../common/layout/Panel.vue'
import { useConfirm } from '../../composables/ui/useConfirm'
import { useSavedKeys } from '../../composables/settings/useSavedKeys'
import { useModels } from '../../composables/models/useModels'
import { useToast } from '../../composables/useToast'
import { SAVED_KEYS_TAG, masterKeyPlace, masterKeyWayBack, storedKeyLabel } from '../../domain/savedKeys'

// Settings · Security: whether the stored keys can be read, where the key that opens them lives, and what is stored (names
// only). When they cannot be read nothing is saved over them; this card is the way out.
const { status, error, busy, load, startAgain } = useSavedKeys()
const { confirm } = useConfirm()
const toast = useToast()
const { refresh: refreshModels } = useModels()

const tag = computed(() => (status.value ? SAVED_KEYS_TAG[status.value.state] : null))
const stored = computed(() => status.value?.stored.map(storedKeyLabel).join(', ') || 'Nothing yet')

onMounted(load)

async function askStartAgain() {
  const ok = await confirm({
    title: 'Start again with no saved keys?',
    message: 'The current file is copied aside first, so the right master key can still open it. You then enter each API key, token and password again.',
    type: 'warning',
    confirmText: 'Start again',
  })
  if (!ok || !(await startAgain())) return
  toast.success('Started again. You can now save your keys.')
  await refreshModels() // the warning at the top of every page follows the model state
}
</script>

<template>
  <Panel
    title="Saved keys"
    info="API keys, tokens and passwords are kept encrypted in secrets.json. The master key opens them: keep a copy of it somewhere safe, away from this computer. A backup leaves both out."
  >
    <div class="flex flex-col gap-3" data-test="saved-keys">
      <Callout v-if="status?.state === 'unreadable'" tone="error" title="The saved keys cannot be read">
        The master key does not open them, or the file is damaged. Nothing has been deleted, and nothing can be saved until this is
        fixed. {{ masterKeyWayBack(status.key_source) }} If not, start again.
        <template #actions>
          <BaseButton size="sm" variant="secondary" :disabled="busy" data-test="start-again" @click="askStartAgain">Start again…</BaseButton>
        </template>
      </Callout>
      <Callout v-else-if="status?.state === 'newer'" tone="warning" title="Saved by a newer version">
        The keys still work, but this version cannot change them. Update the program, or start again.
        <template #actions>
          <BaseButton size="sm" variant="secondary" :disabled="busy" data-test="start-again" @click="askStartAgain">Start again…</BaseButton>
        </template>
      </Callout>

      <Callout v-if="error" tone="error" :title="error">
        <template #actions><BaseButton size="sm" variant="secondary" :disabled="busy" @click="load">Try again</BaseButton></template>
      </Callout>

      <FactList v-if="status && tag">
        <FactRow label="State"><StatusTag :state="tag.state" :label="tag.label" /></FactRow>
        <FactRow label="Master key">{{ masterKeyPlace(status.key_source) }}</FactRow>
        <FactRow v-if="status.state !== 'unreadable'" label="Stored"><span data-test="saved-keys-stored">{{ stored }}</span></FactRow>
        <FactRow v-if="status.set_aside.length" label="Kept from before"><span class="font-mono">{{ status.set_aside.join(', ') }}</span></FactRow>
      </FactList>
    </div>
  </Panel>
</template>
