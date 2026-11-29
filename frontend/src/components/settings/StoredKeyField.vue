<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useToolSecrets } from "../../composables/useToolSecrets"
import { useConfirm } from "../../composables/ui/useConfirm"
import BaseButton from "../common/buttons/BaseButton.vue"
import FormField from "../common/forms/FormField.vue"

// One stored credential, shown the way every provider key is: bullets and the last four once saved, never editable text, so the mask can never be sent
// back as the key. Typing marks it unsaved (`dirty`); the section that holds it saves it first through `saveDirty`, then saves its own settings. The
// category and name pick the secret (weather:<provider>); a new name loads its own mask.
const props = defineProps<{ category: string; name: string; label: string; hint?: string; removeTitle: string; removeMessage: string }>()
const emit = defineEmits<{ (e: "dirty-change", dirty: boolean): void; (e: "removed"): void }>()

const secrets = useToolSecrets(props.category)
const { confirm } = useConfirm()
const keyValue = ref("")
const showKey = ref(false)
const replacing = ref(false)
const loading = ref(false)
const error = ref("")

const hasKey = computed<boolean>(() => keyValue.value !== "" && !replacing.value)
const tail = computed<string>(() => (keyValue.value.length > 4 ? keyValue.value.slice(-4) : ""))
const mask = computed<string>(() => (tail.value ? "••••••••" + tail.value : ""))
const dirty = computed(() => secrets.isDirty.value)
watch(dirty, (d) => emit("dirty-change", d), { immediate: true })

async function load(name: string) {
  if (!name) {
    keyValue.value = ""
    return
  }
  loading.value = true
  replacing.value = false
  try {
    await secrets.load(name)
    keyValue.value = secrets.tokens.value[name]?.masked ?? ""
  } finally {
    loading.value = false
  }
}
watch(() => props.name, (n) => void load(n), { immediate: true })

function onInput(value: string) {
  keyValue.value = value
  secrets.ensureTracked(props.name)
  secrets.tokens.value[props.name]!.dirty = value !== "" ? value : null
}
function startReplace() {
  replacing.value = true
  showKey.value = false
  keyValue.value = ""
  secrets.ensureTracked(props.name)
  secrets.tokens.value[props.name]!.dirty = null
}
function cancel() {
  replacing.value = false
  if (secrets.tokens.value[props.name]) secrets.tokens.value[props.name]!.dirty = null
  keyValue.value = secrets.tokens.value[props.name]?.masked ?? ""
}
async function remove() {
  const ok = await confirm({ title: props.removeTitle, message: props.removeMessage, type: "warning", confirmText: "Remove key" })
  if (!ok) return
  error.value = await secrets.clear(props.name)
  if (error.value) return
  replacing.value = false
  keyValue.value = secrets.tokens.value[props.name]?.masked ?? ""
  emit("removed")
}

// Saves a typed key. Returns false, with the reason in `error`, when it could not be stored; true when there was nothing to save or it was saved.
async function saveDirty(): Promise<boolean> {
  error.value = ""
  const ok = await secrets.saveDirty(error)
  if (ok) {
    replacing.value = false
    keyValue.value = secrets.tokens.value[props.name]?.masked ?? keyValue.value
  }
  return ok
}
function discard() {
  error.value = ""
  secrets.discard()
  cancel()
}
defineExpose({ saveDirty, discard, dirty, hasKey })
</script>

<template>
  <FormField :label="label" :hint="hint">
    <template #default="{ id, describedBy }">
      <div class="flex min-w-0 flex-wrap items-center gap-2" :aria-busy="loading">
        <span
          v-if="hasKey"
          data-test="key-mask"
          :aria-describedby="describedBy"
          class="flex h-8 min-w-0 flex-1 items-center rounded-[var(--radius-md)] border border-hairline bg-surface-raised px-2.5 font-mono text-[length:var(--text-small)] text-muted"
        >{{ mask }}</span>
        <input
          v-else
          :id="id"
          :value="keyValue"
          :type="showKey ? 'text' : 'password'"
          :aria-describedby="describedBy"
          autocomplete="off"
          spellcheck="false"
          class="form-control min-w-0 flex-1 font-mono"
          :placeholder="replacing ? 'Enter the new key' : 'Paste the key'"
          data-test="key-input"
          @input="onInput(($event.target as HTMLInputElement).value)"
        />
        <BaseButton v-if="!hasKey" variant="ghost" size="sm" class-name="max-sm:!h-11" :aria-pressed="showKey" @click="showKey = !showKey">{{ showKey ? "Hide" : "Show" }}</BaseButton>
        <BaseButton v-if="hasKey" variant="secondary" size="sm" class-name="max-sm:!h-11" data-test="key-replace" @click="startReplace">Replace key</BaseButton>
        <BaseButton v-if="replacing" variant="ghost" size="sm" class-name="max-sm:!h-11" @click="cancel">Cancel</BaseButton>
        <BaseButton v-if="hasKey || replacing" variant="ghost" size="sm" icon="trash" icon-only label="Remove stored key" class-name="max-sm:!h-11 max-sm:!w-11" data-test="key-remove" @click="remove" />
      </div>
      <p v-if="error" role="alert" class="m-0 mt-1 text-[length:var(--text-small)] text-state-error">{{ error }}</p>
    </template>
  </FormField>
</template>
