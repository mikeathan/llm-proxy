<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue"
import type { CustomTheme, PresetId, ThemeDraft, ThemeGroup, ThemeInput } from "../../types/theme"
import type { ChoiceOption, OverflowMenuItem } from "../../types/ui"
import { useTheme } from "../../composables/ui/useTheme"
import { useConfirm } from "../../composables/ui/useConfirm"
import { useToast } from "../../composables/useToast"
import { useScrollEdges } from "../../composables/ui/useScrollEdges"
import { ACCENTS, accentChannels } from "../../theme/accent"
import { channelsToHex } from "../../theme/colour"
import { completeOverrides } from "../../theme/complete"
import { PRESETS } from "../../theme/presets"
import { ACCENT_IDS, RETIRED_PRESET_IDS, THEME_GROUPS } from "../../types/theme"
import type { AccentId } from "../../types/theme"
import { validateCustomTheme } from "../../theme/validate"
import { draftFromPreset, draftFromTheme, tokenStyle } from "../../theme/themeDraft"
import { downloadText } from "../../utils/download"
import {
  CHANGE_COLOURS, COPY_THEME, COPY_THEME_HINT, FOLLOW_SYSTEM, IMPORT_THEME, NO_OWN_THEMES, OWN_ACCENT_NOTE, OWN_GROUP, OWN_GROUP_LABEL, OWN_THEMES_KEPT, SURPRISE_ME,
  THEME_ACTIONS, THEME_GROUP_LABELS, THEME_GROUPS_LABEL,
} from "../../constants/appearance"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import ThemeSample from "./ThemeSample.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import ToggleField from "../common/forms/ToggleField.vue"
import Callout from "../common/feedback/Callout.vue"
import ThemeEditor from "./ThemeEditor.vue"

// Settings · Appearance (plan D2 / D3): one large sample of the app beside the choices, the themes by kind with the owner's own among them. A theme
// applies the moment it is picked; custom themes are created by duplicating a theme or importing a file,
// edited in ThemeEditor (which takes the page's place while it is open), exported to keep a copy (they live in this browser
// only) and deleted after confirmation. Every path goes through the one
// validator in useTheme; a rejected file changes nothing. An open editor with
// edits is reported to the page's unsaved-change guard via dirty-change.
const emit = defineEmits<{ (e: "dirty-change", dirty: boolean): void }>()

const theme = useTheme()
const { confirm } = useConfirm()
const toast = useToast()

// A theme file is a few kilobytes; anything far larger is not one.
const IMPORT_MAX_BYTES = 64 * 1024
const JSON_TYPE = "application/json"
const COPY_SUFFIX = " copy"

// ── Theme choice ───────────────────────────────────────────────────────────
const followsSystem = computed({
  get: () => theme.selection.value === null,
  set: (follow: boolean) => (follow ? theme.followSystem() : theme.selectPreset(theme.current.value.presetId)),
})
const selectedPreset = computed(() => (theme.selection.value?.kind === "preset" ? theme.selection.value.id : null))
const current = theme.current
const activeCustom = computed(() =>
  theme.selection.value?.kind === "custom" ? theme.customThemes.value.find((t) => t.id === theme.selection.value?.id) : undefined,
)
const currentLabel = computed(() => activeCustom.value?.label ?? PRESETS[current.value.presetId].label)
// A retired preset is listed only while it is the one in use, so what is chosen can always be seen.
const offered = computed(() => theme.presets.filter((p) => !RETIRED_PRESET_IDS.includes(p.id) || p.id === selectedPreset.value))

const GROUP_OPTIONS: ChoiceOption[] = [...THEME_GROUPS.map((id) => ({ value: id, label: THEME_GROUP_LABELS[id] })), { value: OWN_GROUP, label: OWN_GROUP_LABEL }]
const groupInUse = (): ThemeGroup | typeof OWN_GROUP => (activeCustom.value ? OWN_GROUP : PRESETS[current.value.presetId].group)
const group = ref<string>(groupInUse())
watch(() => current.value.themeId, () => { group.value = groupInUse() })
const own = computed(() => group.value === OWN_GROUP)
const choices = computed(() =>
  own.value
    ? theme.customThemes.value.map((t) => ({ id: t.id, label: t.label, preset: t.base, style: tokenStyle(completeOverrides(t.base, t.overrides)), note: ownNote(t), checked: activeCustom.value?.id === t.id }))
    : offered.value.filter((p) => p.group === group.value).map((p) => ({ id: p.id, label: p.label, preset: p.id, style: undefined, note: "", checked: selectedPreset.value === p.id })),
)
const choose = (choice: { id: string; preset: PresetId }) => (own.value ? theme.selectCustom(choice.id) : theme.selectPreset(choice.preset))

function surprise() {
  const others = offered.value.filter((p) => p.id !== current.value.themeId && !RETIRED_PRESET_IDS.includes(p.id))
  theme.selectPreset(others[Math.floor(Math.random() * others.length)]!.id)
}

// On a phone the themes are one row that scrolls sideways; the one in use is brought into it, without moving the page.
const strip = ref<HTMLElement | null>(null)
const { moreBefore, moreAfter } = useScrollEdges(strip)
async function reveal() {
  await nextTick()
  const chosen = strip.value?.querySelector<HTMLElement>("input:checked")?.parentElement
  if (strip.value && chosen) strip.value.scrollLeft = chosen.offsetLeft - (strip.value.clientWidth - chosen.offsetWidth) / 2
}
onMounted(reveal)
watch([group, () => current.value.themeId], reveal)

// ── Accent ─────────────────────────────────────────────────────────────────
// A colour over any built-in theme: the logo, the current-page marker, focus and the
// primary button's edge. A custom theme sets its own colours, so it has no accent choice.
const DEFAULT_ACCENT = "default"
const FALLBACK_CUSTOM_ACCENT = "#ff6a3d"
const selectedAccent = computed(() => {
  const choice = theme.accent.value
  return !choice ? DEFAULT_ACCENT : choice.kind === "named" ? choice.id : "custom"
})
const customAccentHex = computed(() => {
  const choice = theme.accent.value
  return choice?.kind === "custom" ? choice.hex : FALLBACK_CUSTOM_ACCENT
})
// No custom colour yet: the wheel says any can be picked.
const ANY_COLOUR = `conic-gradient(${[...ACCENT_IDS.slice(0, 8), ACCENT_IDS[0]].map((id) => `rgb(${ACCENTS[id].rgb.join(" ")})`).join(", ")})`
/** The accent of the theme it is drawn in. */
const ACCENT_BLEND = "linear-gradient(135deg, rgb(var(--accent-brand)), rgb(var(--accent-blend)))"
const swatchFill = (id: AccentId) => {
  const { rgb, blend = rgb } = ACCENTS[id]
  return `linear-gradient(135deg, rgb(${rgb.join(" ")}), rgb(${blend.join(" ")}))`
}
const accentLabel = computed(() => (selectedAccent.value === "custom" ? "Custom" : selectedAccent.value === DEFAULT_ACCENT ? "" : ACCENTS[selectedAccent.value as AccentId].label))
const pickAccent = (id: AccentId | typeof DEFAULT_ACCENT) => theme.setAccent(id === DEFAULT_ACCENT ? null : { kind: "named", id })
const pickCustomAccent = (event: Event) => theme.setAccent({ kind: "custom", hex: (event.target as HTMLInputElement).value })
const customSwatch = computed(() => {
  const choice = theme.accent.value
  const rgb = choice?.kind === "custom" ? accentChannels(choice) : null
  return rgb ? channelsToHex(rgb) : null
})

// ── Custom themes ──────────────────────────────────────────────────────────
const takenIds = computed(() => theme.customThemes.value.map((t) => t.id))

function ownNote(t: CustomTheme): string {
  const result = validateCustomTheme(t)
  const failing = result.ok ? result.contrastFailures.length : 0
  return `From ${PRESETS[t.base].label}${failing ? `, ${failing} colour ${failing === 1 ? "pair" : "pairs"} hard to read` : ""}`
}

const ACTIONS: readonly OverflowMenuItem[] = [
  { id: "edit", label: "Edit" },
  { id: "duplicate", label: "Duplicate" },
  { id: "export", label: "Export" },
  { id: "delete", label: "Delete", danger: true, separated: true },
]
function act(id: string, action: string) {
  const t = theme.customThemes.value.find((c) => c.id === id)
  if (!t) return
  if (action === "edit") void editCustom(t)
  else if (action === "duplicate") void duplicateCustom(t)
  else if (action === "export") exportTheme(t)
  else void remove(t)
}

async function remove(t: CustomTheme) {
  const ok = await confirm({
    title: `Delete ${t.label}?`,
    message:
      activeCustom.value?.id === t.id
        ? `It is the theme in use; the page switches to ${PRESETS[t.base].label}. Export it first to keep a copy.`
        : "Custom themes live in this browser only. Export it first to keep a copy.",
    type: "warning",
    confirmText: "Delete theme",
  })
  if (ok) theme.deleteCustomTheme(t.id)
}

function exportTheme(t: CustomTheme) {
  const json = theme.exportTheme(t.id)
  if (json) downloadText(`${t.id}.theme.json`, json, JSON_TYPE)
}

// ── Editor ─────────────────────────────────────────────────────────────────
const editor = ref<{ draft: ThemeDraft; isNew: boolean; lockId: boolean; key: number } | null>(null)
const editorDirty = ref(false)
let editorSeq = 0
watch(editorDirty, (dirty) => emit("dirty-change", dirty))

async function openEditor(draft: ThemeDraft, isNew: boolean, lockId = false) {
  if (editor.value && editorDirty.value && !(await confirmDiscard())) return
  editorDirty.value = false
  editor.value = { draft, isNew, lockId, key: ++editorSeq }
}

const confirmDiscard = () =>
  confirm({ title: "Discard theme edits?", message: "Your changes to this theme are not saved.", type: "warning", confirmText: "Discard", cancelText: "Keep editing" })

function closeEditor() {
  editorDirty.value = false
  editor.value = null
  void reveal()
}

async function cancelEditor() {
  if (editorDirty.value && !(await confirmDiscard())) return
  closeEditor()
}

const duplicatePreset = (id: PresetId) => openEditor(draftFromPreset(id, `${PRESETS[id].label}${COPY_SUFFIX}`, takenIds.value), true)
// A copy keeps the theme's values under a new name and id.
const duplicateCustom = (t: CustomTheme) =>
  openEditor({ ...draftFromPreset(t.base, `${t.label}${COPY_SUFFIX}`, takenIds.value), values: draftFromTheme(t).values }, true)
const copyCurrent = () => (activeCustom.value ? duplicateCustom(activeCustom.value) : duplicatePreset(current.value.presetId))
const editCustom = (t: CustomTheme) => openEditor(draftFromTheme(t), false)

function saveFromEditor({ input, acknowledgeContrast }: { input: ThemeInput; acknowledgeContrast: boolean }) {
  const { result, saved } = theme.saveCustomTheme(input, { acknowledgeContrast })
  if (!saved) {
    toast.error(`Could not save the theme: ${result.ok ? "acknowledge the contrast failures first" : result.errors.join("; ")}`)
    return
  }
  toast.success(`Saved ${input.label}`)
  group.value = OWN_GROUP
  closeEditor()
}

// ── Import ─────────────────────────────────────────────────────────────────
const fileInput = ref<HTMLInputElement | null>(null)
const importError = ref<{ file: string; reasons: string[] } | null>(null)

async function onFileChosen(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ""
  if (file) await importFile(file)
}

async function importFile(file: File) {
  importError.value = null
  const reject = (reasons: string[]) => (importError.value = { file: file.name, reasons })
  if (file.size > IMPORT_MAX_BYTES) return reject([`the file is larger than ${IMPORT_MAX_BYTES / 1024} KB, so it is not a theme file`])

  let parsed: unknown
  try {
    parsed = JSON.parse(await file.text())
  } catch {
    return reject(["the file is not valid JSON"])
  }
  const result = validateCustomTheme(parsed)
  if (!result.ok) return reject(result.errors)

  const existing = theme.customThemes.value.find((t) => t.id === result.theme.id)
  if (existing) {
    const ok = await confirm({
      title: `Replace ${existing.label}?`,
      message: `The file's theme has the same id (${existing.id}) as one you already have. Importing replaces it.`,
      type: "warning",
      confirmText: "Replace",
    })
    if (!ok) return
  }
  // Contrast failures need an explicit acknowledgement: review them in the editor.
  if (result.contrastFailures.length) return openEditor(draftFromTheme(result.theme), true, true)
  theme.saveCustomTheme(result.theme)
  group.value = OWN_GROUP
  toast.success(`Imported ${result.theme.label}`)
}
</script>

<template>
  <ThemeEditor
    v-if="editor"
    :key="editor.key"
    :initial="editor.draft"
    :is-new="editor.isNew"
    :lock-id="editor.lockId"
    :taken-ids="takenIds"
    @save="saveFromEditor"
    @cancel="cancelEditor"
    @dirty-change="editorDirty = $event"
  />
  <div v-else class="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(320px,380px)] lg:gap-8">
    <section aria-label="The theme in use" class="flex min-w-0 flex-col gap-3 lg:sticky lg:top-16">
      <ThemeSample data-test="theme-sample" :preset="current.presetId" :overrides="current.overrides" :label="`Sample of the app in ${currentLabel}`" class="h-[260px] sm:h-[320px] lg:h-[470px]" />
      <div class="flex items-center justify-between gap-3">
        <div class="min-w-0">
          <p class="m-0 truncate text-[length:var(--text-heading)] font-semibold text-primary" data-test="theme-name">{{ currentLabel }}</p>
          <button v-if="activeCustom" type="button" class="hint-link" @click="editCustom(activeCustom)">{{ CHANGE_COLOURS }}</button>
          <button v-else type="button" class="hint-link" @click="copyCurrent">{{ COPY_THEME_HINT }}</button>
        </div>
        <BaseButton variant="secondary" icon="swap" @click="surprise">{{ SURPRISE_ME }}</BaseButton>
      </div>
    </section>

    <div class="flex min-w-0 flex-col gap-5">
      <div v-if="importError" data-test="import-error">
        <Callout tone="error" :title="`${importError.file} was rejected — nothing was imported`">
          <ul class="m-0 pl-4"><li v-for="reason in importError.reasons" :key="reason">{{ reason }}</li></ul>
          <p class="mb-0 mt-1">Use hex, rgb() or hsl() colours and the names an exported theme has, then import again.</p>
          <template #actions><BaseButton variant="ghost" size="sm" @click="importError = null">Dismiss</BaseButton></template>
        </Callout>
      </div>

      <section class="flex min-w-0 flex-col gap-3">
        <SegmentedControl v-model="group" variant="pills" :options="GROUP_OPTIONS" :label="THEME_GROUPS_LABEL" />
        <fieldset class="m-0 min-w-0 border-0 p-0">
          <legend class="sr-only">Theme</legend>
          <div ref="strip" :class="['themes', { 'themes--own': own, 'themes--before': moreBefore, 'themes--after': moreAfter }]" data-test="themes">
            <div v-for="choice in choices" :key="choice.id" class="flex flex-none items-center gap-1">
              <label class="relative block min-w-0 flex-1 cursor-pointer">
                <input type="radio" name="theme" class="peer sr-only" :value="choice.id" :checked="choice.checked" @change="choose(choice)" />
                <!-- Each tile wears its own theme, whatever the page's is. -->
                <span class="tile wash" :data-theme="choice.preset" :style="choice.style">
                  <span aria-hidden="true" class="flex flex-none -space-x-1.5">
                    <i class="dot bg-surface-active"></i><i class="dot bg-text-primary"></i><i class="dot" :style="{ backgroundImage: ACCENT_BLEND }"></i>
                  </span>
                  <span class="min-w-0 max-w-full">
                    <span class="block font-medium sm:truncate">{{ choice.label }}</span>
                    <span v-if="choice.note" class="block text-[length:var(--text-small)] text-muted">{{ choice.note }}</span>
                  </span>
                </span>
              </label>
              <OverflowMenu v-if="own" :label="THEME_ACTIONS(choice.label)" :items="ACTIONS" width="sm:w-[180px]" @select="act(choice.id, $event)" />
            </div>
          </div>
          <p v-if="own" class="m-0 mt-2 text-[length:var(--text-small)] text-muted">{{ choices.length ? OWN_THEMES_KEPT : NO_OWN_THEMES }}</p>
        </fieldset>
        <div class="flex flex-wrap gap-2">
          <BaseButton variant="secondary" icon="copy" @click="copyCurrent">{{ COPY_THEME }}</BaseButton>
          <BaseButton variant="secondary" icon="arrow-up" @click="fileInput?.click()">{{ IMPORT_THEME }}</BaseButton>
          <input ref="fileInput" type="file" accept=".json,application/json" class="sr-only" tabindex="-1" aria-hidden="true" @change="onFileChosen" />
        </div>
      </section>

      <section class="flex flex-col gap-2 border-t border-hairline pt-4">
        <h2 class="m-0 text-[length:var(--text-body)] font-semibold text-primary">Accent<span v-if="accentLabel && !activeCustom" class="font-normal text-muted"> · {{ accentLabel }}</span></h2>
        <p v-if="activeCustom" class="m-0 text-[length:var(--text-small)] text-muted">{{ OWN_ACCENT_NOTE }}</p>
        <fieldset v-else class="m-0 flex min-w-0 flex-wrap items-center gap-x-0.5 border-0 p-0">
          <legend class="sr-only">Accent</legend>
          <label class="relative mr-1.5 block cursor-pointer">
            <input type="radio" name="accent" class="peer sr-only" :value="DEFAULT_ACCENT" :checked="selectedAccent === DEFAULT_ACCENT" @change="pickAccent(DEFAULT_ACCENT)" />
            <span class="own-accent">Theme's own</span>
          </label>
          <label v-for="id in ACCENT_IDS" :key="id" class="accent" :title="ACCENTS[id].label">
            <input type="radio" name="accent" class="peer sr-only" :value="id" :checked="selectedAccent === id" @change="pickAccent(id)" />
            <span aria-hidden="true" class="accent-dot" :style="{ backgroundImage: swatchFill(id) }"></span>
            <span class="sr-only">{{ ACCENTS[id].label }}</span>
          </label>
          <label class="accent" title="Any colour">
            <input type="color" aria-label="Custom accent colour" :value="customAccentHex" class="peer sr-only" @input="pickCustomAccent" />
            <span aria-hidden="true" class="accent-dot" :class="{ 'accent-dot--on': selectedAccent === 'custom' }" :style="{ background: customSwatch ?? ANY_COLOUR }"></span>
          </label>
        </fieldset>
      </section>

      <div class="border-t border-hairline pt-2"><ToggleField v-model="followsSystem" :label="FOLLOW_SYSTEM" /></div>
    </div>
  </div>
</template>

<style scoped>
.themes { @apply grid gap-2.5 p-1 max-lg:grid-cols-2; }
.tile { @apply flex min-h-12 items-center gap-3 rounded-[var(--radius-md)] border border-strong px-3 py-2 text-[length:var(--text-body)] text-primary; }
.dot { @apply h-5 w-5 rounded-full border-2 border-canvas; }
.hint-link { @apply inline-flex min-h-11 items-center rounded-[var(--radius-sm)] border-0 bg-transparent p-0 text-left text-[length:var(--text-small)] text-muted underline-offset-2 hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 sm:min-h-6; }
/* The one in use is ringed in the page's own accent, a little off its edge, so the mark is seen on any theme's colours. */
input:checked + .tile,
input:checked + .accent-dot,
.accent-dot--on { box-shadow: 0 0 0 2px rgb(var(--ring-gap)), 0 0 0 4px rgb(var(--ring)); }
.themes, .accent { --ring-gap: var(--canvas); --ring: var(--accent-brand); }
input:focus-visible + .tile,
input:focus-visible + .accent-dot,
input:focus-visible + .own-accent { @apply outline outline-2 outline-offset-4 outline-focus-ring; }
.own-accent { @apply inline-flex min-h-8 items-center rounded-full border border-control px-3 text-[length:var(--text-small)] text-secondary max-sm:min-h-11; }
input:checked + .own-accent { @apply border-accent-brand font-medium text-primary; }
.accent { @apply relative grid h-10 w-10 cursor-pointer place-items-center max-sm:h-11 max-sm:w-11; }
.accent-dot { @apply h-7 w-7 rounded-full; }
@media (max-width: 639px) {
  .themes--own { @apply grid-cols-1; }
  .themes:not(.themes--own) { @apply -mx-4 flex overflow-x-auto px-4; scrollbar-width: none; --before: 0px; --after: 0px; }
  .themes:not(.themes--own) .tile { @apply w-[7.25rem] flex-col items-start gap-2 p-3; }
  .themes--before:not(.themes--own),
  .themes--after:not(.themes--own) { mask-image: linear-gradient(90deg, transparent, #000 var(--before), #000 calc(100% - var(--after)), transparent); }
  .themes--before:not(.themes--own) { --before: 24px; }
  .themes--after:not(.themes--own) { --after: 24px; }
}
</style>
