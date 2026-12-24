<script setup lang="ts">
import BaseButton from "../common/buttons/BaseButton.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import { usePlaceNames } from "../../composables/places/usePlaceNames"
import { PLACES_WHERE_HINT, PLACES_WHERE_LABEL, PLACES_WHERE_NONE } from "../../constants/places"
import type { GeoPoint, NamedPlace } from "../../types/places"

// Finds a town or landmark by name, when the words are sent (usePlaceNames). Two places can share a name, so each answer says where it is.
// On a phone the button comes with the first letter, so the empty field has the row to itself.
const props = defineProps<{ near: GeoPoint | null }>()
const emit = defineEmits<{ pick: [place: NamedPlace] }>()

const { text, found, busy, error, type, search } = usePlaceNames(() => props.near)

function pick(place: NamedPlace) {
  type("")
  emit("pick", place)
}
</script>

<template>
  <form class="relative flex min-w-0 flex-col gap-1.5" role="search" @submit.prevent="search" @keydown.esc="found = null">
    <div class="flex min-w-0 gap-1.5">
      <SearchInput class="flex-1" :model-value="text" :label="PLACES_WHERE_LABEL" :placeholder="PLACES_WHERE_HINT" @update:model-value="type" />
      <BaseButton type="submit" variant="secondary" size="md" :class-name="text.trim() ? 'sm:!h-8' : 'sm:!h-8 max-sm:hidden'" :loading="busy" :disabled="!text.trim()">Search</BaseButton>
    </div>
    <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ error }}</p>
    <p v-else-if="found && !found.length" role="status" class="m-0 text-[length:var(--text-small)] text-muted">{{ PLACES_WHERE_NONE }}</p>
    <ul v-else-if="found" class="absolute inset-x-0 top-full z-20 m-0 mt-1 flex max-h-[50dvh] list-none flex-col overflow-y-auto rounded-[var(--radius-md)] border border-strong bg-surface-raised p-1" data-test="place-names">
      <li v-for="(p, i) in found" :key="i">
        <button type="button" class="flex min-h-9 w-full flex-col items-start rounded-[var(--radius-sm)] px-2 py-1.5 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" @click="pick(p)">
          <span class="text-primary">{{ p.name }}</span>
          <span v-if="p.where" class="text-[length:var(--text-small)] text-muted">{{ p.where }}</span>
        </button>
      </li>
    </ul>
  </form>
</template>
