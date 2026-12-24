<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue"
import type { ContrastResult, ThemeDraft, ThemeInput, TokenName } from "../../types/theme"
import { PRESETS } from "../../theme/presets"
import { formatContrastRatio } from "../../utils/format/units"
import { TOKEN_REGISTRY } from "../../theme/tokenRegistry"
import { channelsToHex, parseColour } from "../../theme/colour"
import { completeOverrides } from "../../theme/complete"
import { validateCustomTheme } from "../../theme/validate"
import { CONTRAST_PAIRS } from "../../theme/contrastPairs"
import { EDITABLE_TOKENS, draftToInput, previewOverrides, tokenErrors, uniqueThemeId, withoutToken } from "../../theme/themeDraft"
import { EDITOR_ALL, EDITOR_PART_OPTIONS, EDITOR_PARTS, EDITOR_PARTS_LABEL, tokenLabel } from "../../constants/appearance"
import { useResponsiveLayout } from "../../composables/ui/useResponsiveLayout"
import ThemeSample from "./ThemeSample.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import FormField from "../common/forms/FormField.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import BaseToggle from "../common/buttons/BaseToggle.vue"
import Callout from "../common/feedback/Callout.vue"

// The custom-theme editor (plan D2), in the place of the page it was opened from: the few main colours first, in plain words, and one field per
// editable token (derived from the token registry) under All. Checked live by the single validator. A value that is
// not valid for its token blocks Save and never reaches the preview; failing
// contrast pairs are listed and block Save until acknowledged. The preview is a
// scoped sample (its own data-theme + validated overrides) — the page's theme
// changes only when the saved theme is chosen. The page saves (useTheme).
const props = withDefaults(
  defineProps<{
    initial: ThemeDraft
    /** Not saved yet: Save is offered before any change. */
    isNew: boolean
    /** Custom theme ids already in use (a new id avoids them). */
    takenIds: readonly string[]
    /** Keep the draft's id (an imported theme) instead of deriving it from the name. */
    lockId?: boolean
  }>(),
  { lockId: false },
)
const emit = defineEmits<{
  (e: "save", payload: { input: ThemeInput; acknowledgeContrast: boolean }): void
  (e: "cancel"): void
  (e: "dirty-change", dirty: boolean): void
}>()

// A JSON copy: props are reactive proxies, which structuredClone refuses.
const draft = ref<ThemeDraft>(JSON.parse(JSON.stringify(props.initial)) as ThemeDraft)
const acknowledged = ref(false)

const { breakpoint } = useResponsiveLayout()
const phone = computed(() => breakpoint.value === "base")
const part = ref("main")
const all = computed(() => part.value === EDITOR_ALL)
const shown = computed<readonly TokenName[]>(() => (all.value ? EDITABLE_TOKENS : EDITOR_PARTS[part.value] ?? EDITABLE_TOKENS))
const isColour = (name: TokenName) => TOKEN_REGISTRY[name].kind === "colour"
const UNIT_HINT: Partial<Record<string, string>> = { length: "px, 0–64", duration: "ms, 0–2000" }

const deriveId = computed(() => props.isNew && !props.lockId)
watch(
  () => draft.value.label,
  (label) => {
    if (deriveId.value) draft.value.id = uniqueThemeId(label, props.takenIds)
  },
)

const input = computed(() => draftToInput(draft.value))
const result = computed(() => validateCustomTheme(input.value))
const errors = computed(() => (result.value.ok ? [] : result.value.errors))
const rowErrors = computed(() => tokenErrors(errors.value))
// Problems no field on the screen shows: the name's, and those of a token on another part.
const otherErrors = computed(() => [
  ...errors.value.filter((e) => !Object.values(rowErrors.value).includes(e)),
  ...(Object.entries(rowErrors.value) as [TokenName, string][]).filter(([name]) => !shown.value.includes(name)).map(([name, message]) => `${tokenLabel(name)}: ${withoutToken(message)}`),
])
/** Under All a field also says the token's code name, as a theme file writes it. */
const hintOf = (name: TokenName) => [all.value ? `--${name}` : "", UNIT_HINT[TOKEN_REGISTRY[name].kind] ?? ""].filter(Boolean).join(" · ") || undefined
const failures = computed<ContrastResult[]>(() => (result.value.ok ? result.value.contrastFailures : []))

// A different set of failing pairs needs a fresh acknowledgement.
const failureKey = computed(() => failures.value.map((f) => `${f.fg}/${f.bg}`).join(","))
watch(failureKey, () => {
  acknowledged.value = false
})

const dirty = computed(() => JSON.stringify(draft.value) !== JSON.stringify(props.initial))
watch(dirty, (value) => emit("dirty-change", value), { immediate: true })

const canSave = computed(
  () => result.value.ok && (props.isNew || dirty.value) && (!failures.value.length || acknowledged.value),
)

const preview = computed(() => completeOverrides(draft.value.base, previewOverrides(input.value)))
const readable = computed(() => (failures.value.length ? `${failures.value.length} of ${CONTRAST_PAIRS.length} colour pairs are hard to read` : `Everything can be read: all ${CONTRAST_PAIRS.length} colour pairs pass`))

/** The swatch colour of a row: the typed value when it parses, else the base's. */
function swatch(name: TokenName): string {
  const rgb = parseColour(draft.value.values[name] ?? "") ?? parseColour(PRESETS[draft.value.base].tokens[name])
  return rgb ? channelsToHex(rgb) : "transparent"
}

// The editor takes the page's place, so it starts at its own top and is announced by its title.
const title = ref<HTMLElement | null>(null)
onMounted(async () => {
  await nextTick()
  title.value?.focus({ preventScroll: true })
  title.value?.scrollIntoView?.({ block: "nearest" })
})

const ratio = (r: ContrastResult) => formatContrastRatio(r.ratio)

function save() {
  if (!canSave.value) return
  emit("save", { input: input.value, acknowledgeContrast: acknowledged.value })
}
</script>

<template>
  <form class="flex flex-col gap-5" @submit.prevent="save">
    <h2 ref="title" tabindex="-1" class="m-0 scroll-mt-16 text-[length:var(--text-heading)] font-semibold text-primary focus:outline-none">{{ isNew ? "New theme" : `Edit ${initial.label}` }}</h2>

    <div class="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(340px,420px)] lg:gap-8">
      <!-- The sample stays in sight while the fields move under it. -->
      <div class="sticky top-12 z-10 -mx-4 wash-page px-4 py-2 sm:mx-0 sm:px-0 lg:top-14">
        <ThemeSample data-test="theme-preview" :preset="draft.base" :overrides="preview" :compact="phone" label="Theme preview" class="sm:h-[260px] lg:h-[440px]" />
      </div>

      <div class="flex min-w-0 flex-col gap-4">
        <FormField label="Name" :hint="`Based on ${PRESETS[draft.base].label}`">
          <template #default="{ id, describedBy }">
            <input :id="id" v-model="draft.label" :aria-describedby="describedBy" type="text" maxlength="60" class="form-control" autocomplete="off" />
          </template>
        </FormField>
        <SegmentedControl v-model="part" variant="pills" :options="EDITOR_PART_OPTIONS" :label="EDITOR_PARTS_LABEL" />
        <p v-if="all" class="m-0 text-[length:var(--text-small)] text-muted">Colours as hex, rgb() or hsl(), without transparency.</p>
        <div class="grid grid-cols-2 gap-x-3 gap-y-4">
          <FormField v-for="name in shown" :key="name" :label="tokenLabel(name)" :hint="hintOf(name)" :error="rowErrors[name] && withoutToken(rowErrors[name])">
            <template #default="{ id, describedBy, invalid }">
              <div class="flex items-center gap-1.5">
                <input v-if="isColour(name)" type="color" class="swatch" :value="swatch(name)" :aria-label="`Pick a colour: ${tokenLabel(name)}`" @input="draft.values[name] = ($event.target as HTMLInputElement).value" />
                <input
                  :id="id"
                  v-model="draft.values[name]"
                  :data-token="name"
                  :aria-describedby="describedBy"
                  :aria-invalid="invalid"
                  type="text"
                  spellcheck="false"
                  autocomplete="off"
                  class="form-control min-w-0 font-mono"
                />
              </div>
            </template>
          </FormField>
        </div>

        <Callout v-if="otherErrors.length" data-test="theme-errors" tone="error" title="This theme cannot be saved yet">
          <ul class="m-0 pl-4"><li v-for="message in otherErrors" :key="message">{{ message }}</li></ul>
        </Callout>
      <div v-if="failures.length" data-test="contrast-warning" role="alert" class="flex flex-col gap-2">
        <Callout tone="error" :title="`${failures.length} contrast ${failures.length === 1 ? 'pair fails' : 'pairs fail'}`">
          <ul class="m-0 flex flex-col gap-0.5 pl-4">
            <li v-for="f in failures" :key="`${f.fg}/${f.bg}`">
              {{ tokenLabel(f.fg) }} on {{ tokenLabel(f.bg) }} is
              <span class="font-mono tabular-nums">{{ ratio(f) }}</span>; {{ f.role }} needs <span class="font-mono tabular-nums">{{ f.min }}:1</span>.
            </li>
          </ul>
          <template #actions>
            <BaseToggle v-model="acknowledged" label="I understand some text may be hard to read — save anyway" />
          </template>
        </Callout>
      </div>

      <div class="flex flex-wrap items-center justify-end gap-2">
        <p v-if="!errors.length" class="m-0 w-full text-[length:var(--text-small)] text-muted">{{ readable }}</p>
        <BaseButton variant="ghost" @click="$emit('cancel')">Cancel</BaseButton>
        <!-- A plain button: a submit button would fire save twice (click + submit). -->
        <BaseButton variant="primary" icon="check" :disabled="!canSave" @click="save">Save theme</BaseButton>
      </div>
      </div>
    </div>
  </form>
</template>

<style scoped lang="postcss">
.swatch { @apply h-[30px] w-9 flex-none cursor-pointer rounded-[var(--radius-sm)] border border-control bg-transparent p-0.5 max-sm:h-11 max-sm:w-11 focus-visible:outline-none focus-visible:ring-2; }
.swatch::-webkit-color-swatch-wrapper { padding: 0; }
.swatch::-webkit-color-swatch { border: 0; border-radius: 4px; }
</style>
