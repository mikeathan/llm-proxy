<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import MicroLabel from "../common/display/MicroLabel.vue"
import PopoverPanel from "../common/layout/PopoverPanel.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import { sameWords } from "../../composables/places/usePlaces"
import { useDismissable } from "../../composables/ui/useDismissable"
import {
  KINDS_ADD, KINDS_DROP, KINDS_FIND, KINDS_HINT, KINDS_KEEP, KINDS_MORE, KINDS_NOTE, KINDS_OWN, KINDS_RESET, KINDS_SEARCH, KINDS_TITLE, PLACES_KINDS_LABEL,
} from "../../constants/places"
import type { PlacesKind, PlacesQuick } from "../../types/places"

// The owner's row of quick searches, and behind More every category there is: a press searches, + keeps it in the row. Words that are no category can be kept
// too ("Parcelforce"). What was searched last and is not in the row stands at its end, so the row always says what is on the map.
const props = defineProps<{ kinds: PlacesKind[]; quick: PlacesQuick[]; what: string; busy: boolean }>()
const emit = defineEmits<{ pick: [what: string]; toggle: [quick: PlacesQuick]; reset: [] }>()

const open = ref(false)
const text = ref("")
const root = ref<HTMLElement | null>(null)
useDismissable(root, open)

const labelOf = (what: string) => props.kinds.find((k) => k.id === what)?.label ?? what
const inRow = (what: string) => props.quick.some((q) => sameWords(q.what, what))
const options = computed(() => {
  const row = props.quick.map((q) => ({ value: q.what, label: q.label }))
  return inRow(props.what) ? row : [...row, { value: props.what, label: labelOf(props.what) }]
})
const chosen = computed(() => options.value.find((o) => sameWords(o.value, props.what))?.value ?? "")

const own = computed(() => props.quick.filter((q) => !props.kinds.some((k) => k.id === q.what)).map((q) => ({ id: q.what, label: q.label, group: KINDS_OWN })))
const typed = computed(() => text.value.trim())
const all = computed(() => [...own.value, ...props.kinds])
const known = computed(() => all.value.some((k) => sameWords(k.label, typed.value)))
const groups = computed(() => {
  const words = typed.value.toLowerCase()
  const byName = new Map<string, PlacesKind[]>()
  for (const k of all.value) {
    if (words && !`${k.label} ${k.group}`.toLowerCase().includes(words)) continue
    byName.set(k.group, [...(byName.get(k.group) ?? []), k])
  }
  return [...byName].map(([name, items]) => ({ name, items }))
})

function pick(what: string) {
  open.value = false
  text.value = ""
  emit("pick", what)
}
function find() {
  if (typed.value) pick(all.value.find((k) => sameWords(k.label, typed.value))?.id ?? typed.value)
}
function keep() {
  emit("toggle", { what: typed.value, label: typed.value })
  text.value = ""
}
</script>

<template>
  <div class="flex min-w-0 items-center gap-2">
    <div class="min-w-0 max-sm:flex-1"><SegmentedControl :model-value="chosen" :options="options" :label="PLACES_KINDS_LABEL" variant="pills" data-test="quick-row" @update:model-value="emit('pick', $event)" /></div>
    <div ref="root" class="relative flex-none">
      <BaseButton variant="ghost" icon="chevron-down" class-name="!font-sans" :aria-expanded="open" aria-haspopup="dialog" data-test="kinds-more" @click="open = !open">{{ KINDS_MORE }}</BaseButton>
      <PopoverPanel v-if="open" id="places-kinds" :title="KINDS_TITLE" width="sm:w-[440px]" align="right" class="sm:!max-h-[min(560px,70dvh)]" @close="open = false">
        <form class="flex flex-col gap-2 border-b border-hairline p-3" @submit.prevent="find">
          <SearchInput v-model="text" :label="KINDS_FIND" :placeholder="KINDS_HINT" />
          <div v-if="typed && !known" class="flex flex-wrap gap-1.5" data-test="kinds-own">
            <BaseButton type="submit" size="sm" class-name="max-w-full overflow-hidden">{{ KINDS_SEARCH(typed) }}</BaseButton>
            <BaseButton size="sm" variant="secondary" icon="plus" class-name="max-w-full overflow-hidden" :disabled="busy || inRow(typed)" @click="keep">{{ KINDS_KEEP(typed) }}</BaseButton>
          </div>
          <p v-else class="m-0 text-[length:var(--text-small)] text-muted">{{ KINDS_NOTE }}</p>
        </form>
        <section v-for="g in groups" :key="g.name" class="px-3 pb-1 pt-2.5">
          <MicroLabel>{{ g.name }}</MicroLabel>
          <ul class="m-0 mt-1 grid list-none grid-cols-2 gap-x-3 p-0">
            <li v-for="k in g.items" :key="k.id" class="flex min-w-0 items-center" :data-kind="k.id">
              <button type="button" class="min-h-8 min-w-0 flex-1 truncate rounded-[var(--radius-sm)] px-1.5 text-left text-[length:var(--text-small)] text-primary hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" @click="pick(k.id)">{{ k.label }}</button>
              <BaseButton
                size="sm" :variant="inRow(k.id) ? 'secondary' : 'ghost'" :icon="inRow(k.id) ? 'check' : 'plus'" icon-only :aria-pressed="inRow(k.id)" :disabled="busy"
                :label="inRow(k.id) ? KINDS_DROP(k.label) : KINDS_ADD(k.label)" @click="emit('toggle', { what: k.id, label: k.label })"
              />
            </li>
          </ul>
        </section>
        <div class="mt-1 border-t border-hairline p-2"><BaseButton size="sm" variant="ghost" :disabled="busy" @click="emit('reset')">{{ KINDS_RESET }}</BaseButton></div>
      </PopoverPanel>
    </div>
  </div>
</template>
