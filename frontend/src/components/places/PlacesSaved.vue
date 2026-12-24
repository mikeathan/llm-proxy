<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import MicroLabel from "../common/display/MicroLabel.vue"
import PopoverPanel from "../common/layout/PopoverPanel.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import { useDismissable } from "../../composables/ui/useDismissable"
import { pointFrom } from "../../utils/places/geo"
import {
  PLACES_POINT_GO, PLACES_POINT_HINT, PLACES_POINT_LABEL, PLACES_POINT_WRONG, PLACES_SAVED_AROUND, PLACES_SAVED_FAVOURITES, PLACES_SAVED_FIND, PLACES_SAVED_NONE,
  PLACES_SAVED_REST, PLACES_SAVED_SHORT, PLACES_SAVED_TITLE, PLACES_START_TYPE,
} from "../../constants/places"
import type { GeoPoint, PlacesPin } from "../../types/places"

// The saved places, one press away from anywhere on the board: a name takes the map straight there, the glass looks around it. Favourites come first, then the
// owner's groups. Coordinates can be typed too, which drops a pin there.
const props = defineProps<{ flat?: boolean; saved: PlacesPin[]; start?: PlacesPin }>()
const emit = defineEmits<{ go: [pin: PlacesPin]; around: [pin: PlacesPin]; point: [at: GeoPoint] }>()

const FILTER_FROM = 7
const open = ref(false)
const text = ref("")
const typed = ref("")
const wrong = ref(false)
const root = ref<HTMLElement | null>(null)
useDismissable(root, open)

const words = computed(() => (props.saved.length ? `${PLACES_SAVED_SHORT} (${props.saved.length})` : PLACES_SAVED_SHORT))
const groups = computed(() => {
  const words = text.value.trim().toLowerCase()
  const fits = props.saved.filter((p) => `${p.name} ${p.group ?? ""} ${p.note ?? ""}`.toLowerCase().includes(words)).sort((a, b) => a.name.localeCompare(b.name))
  const rest = fits.filter((p) => !p.favourite)
  const names = [...new Set(rest.map((p) => p.group ?? ""))].sort((a, b) => Number(!a) - Number(!b) || a.localeCompare(b))
  return [
    { name: PLACES_SAVED_FAVOURITES, items: fits.filter((p) => p.favourite) },
    ...names.map((name) => ({ name: name || PLACES_SAVED_REST, items: rest.filter((p) => (p.group ?? "") === name) })),
  ].filter((g) => g.items.length)
})

function go(pin: PlacesPin) {
  open.value = false
  emit("go", pin)
}
function around(pin: PlacesPin) {
  open.value = false
  emit("around", pin)
}
function goToPoint() {
  const at = pointFrom(typed.value)
  wrong.value = !at
  if (!at) return
  open.value = false
  typed.value = ""
  emit("point", at)
}
</script>

<template>
  <div ref="root" class="relative flex-none">
    <BaseButton variant="secondary" icon="pin" :aria-label="flat ? words : undefined" :title="flat ? words : undefined" :aria-expanded="open" aria-haspopup="dialog" data-test="places-saved" @click="open = !open">
      {{ flat ? "" : words }}
    </BaseButton>
    <PopoverPanel v-if="open" id="places-saved" :title="PLACES_SAVED_TITLE" width="sm:w-[340px]" @close="open = false">
      <div v-if="saved.length >= FILTER_FROM" class="border-b border-hairline p-2"><SearchInput v-model="text" :label="PLACES_SAVED_FIND" /></div>
      <div class="max-h-[min(380px,50dvh)] overflow-y-auto py-1" data-test="saved-list">
        <p v-if="!saved.length" class="m-0 px-3 py-2 text-[length:var(--text-small)] text-muted">{{ PLACES_SAVED_NONE }}</p>
        <section v-for="g in [...(start && !text ? [{ name: '', items: [start] }] : []), ...groups]" :key="g.name" class="px-1.5 py-1">
          <MicroLabel v-if="g.name && (groups.length > 1 || g.name !== PLACES_SAVED_REST)" class="px-1.5">{{ g.name }}</MicroLabel>
          <ul class="m-0 list-none p-0">
            <li v-for="s in g.items" :key="s.id" class="flex min-w-0 items-center">
              <button type="button" class="flex min-h-9 min-w-0 flex-1 flex-col items-start justify-center rounded-[var(--radius-sm)] px-1.5 py-1 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" @click="go(s)">
                <span class="max-w-full truncate text-primary">{{ s.name }}</span>
                <span v-if="s.note || !g.name" class="max-w-full truncate text-[length:var(--text-small)] text-muted">{{ s.note || PLACES_START_TYPE }}</span>
              </button>
              <BaseButton size="sm" variant="ghost" icon="search" icon-only :label="PLACES_SAVED_AROUND(s.name)" @click="around(s)" />
            </li>
          </ul>
        </section>
      </div>
      <form class="flex flex-col gap-1.5 border-t border-hairline p-2" @submit.prevent="goToPoint">
        <div class="flex gap-1.5">
          <input v-model="typed" type="text" inputmode="text" :aria-label="PLACES_POINT_LABEL" :placeholder="`${PLACES_POINT_LABEL}: ${PLACES_POINT_HINT}`" class="form-control min-w-0 flex-1" data-test="point-input" @input="wrong = false" />
          <BaseButton type="submit" variant="secondary" class-name="sm:!h-8" :disabled="!typed.trim()">{{ PLACES_POINT_GO }}</BaseButton>
        </div>
        <p v-if="wrong" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ PLACES_POINT_WRONG }}</p>
      </form>
    </PopoverPanel>
  </div>
</template>
