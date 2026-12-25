<script setup lang="ts">
import { computed, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import MicroLabel from "../common/display/MicroLabel.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import Icon from "../icons/Icon.vue"
import PlaceWords from "./PlaceWords.vue"
import { usePlaceDetails } from "../../composables/places/usePlaceDetails"
import { useAskPanel } from "../../composables/ui/useAskPanel"
import { placePhotoUrl } from "../../services/places/placesService"
import { osmLink } from "../../utils/places/geo"
import { hoursLines, openWords } from "../../utils/places/hours"
import { formatDistance } from "../../utils/format/distance"
import {
  PLACE_ADDRESS, PLACE_AROUND, PLACE_ARTICLE, PLACE_ASK, PLACE_BARE, PLACE_CHECKED, PLACE_EDIT, PLACE_FACTS, PLACE_FAILED, PLACE_HOURS,
  PLACE_LOADING, PLACE_MENU, PLACE_OPEN_NOTE, PLACE_PHONE, PLACE_PHOTO_CREDIT, PLACE_UNSAVE, PLACE_WEBSITE, PLACES_FAILED_NEXT, PLACES_OSM_LINK, PLACES_RETRY,
  PLACES_SAVE, ROUTE_TITLE, placeQuestion,
} from "../../constants/places"
import type { PinWords, PlaceSubject, PlacesPin } from "../../types/places"

// Everything known of one place, in the space of the list: a picture and a few sentences where an encyclopedia has them, whether it is open, how to reach it,
// and what to do next. All of it was written by others, so it is only ever set as text, and only http(s) addresses the server checked become links.
const props = defineProps<{ subject: PlaceSubject; back: string; saved: PlacesPin | null; saving: boolean; groups: string[] }>()
const emit = defineEmits<{ close: []; save: [name: string]; change: [words: PinWords]; remove: []; look: []; directions: [] }>()

const { details, busy, error, read } = usePlaceDetails(() => props.subject)
const askPanel = useAskPanel()
const editing = ref(false)
const pictureGone = ref(false)
watch(() => props.subject, () => {
  editing.value = false
  pictureGone.value = false
})

const LINK = "inline-flex items-center gap-1 text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11"
const name = computed(() => props.saved?.name ?? details.value?.name ?? props.subject.name)
const type = computed(() => details.value?.type || props.subject.type)
const line = computed(() => [type.value, props.subject.meters === undefined ? "" : formatDistance(props.subject.meters)].filter(Boolean).join(", "))
const photo = computed(() => (pictureGone.value ? undefined : details.value?.photo))
const osm = computed(() => osmLink(props.subject.id))
const contact = computed(() => {
  const d = details.value
  return d ? [{ label: PLACE_ADDRESS, value: d.address }, { label: PLACE_PHONE, value: d.phone }].filter((r) => r.value) : []
})
const bare = computed(() => {
  const d = details.value
  return !!d && !d.about && !d.hours && !d.website && !contact.value.length && !d.facts?.length
})
const ask = () => askPanel.ask(placeQuestion(details.value?.name ?? props.subject.name, type.value, details.value?.address ?? ""))
function change(words: PinWords) {
  editing.value = false
  emit("change", words)
}
</script>

<template>
  <article class="flex flex-col" :aria-label="name" data-test="place-details">
    <div class="sticky top-0 z-[1] border-b border-hairline bg-surface px-1.5 py-1 sm:max-lg:static">
      <BaseButton size="sm" variant="ghost" icon="chevron-left" data-test="place-back" @click="emit('close')">{{ back }}</BaseButton>
    </div>
    <figure v-if="photo?.id" class="m-0">
      <img :src="placePhotoUrl(photo.id)" :alt="name" class="block max-h-[220px] w-full bg-surface-raised object-cover" data-test="place-photo" @error="pictureGone = true" />
      <figcaption class="px-3 pt-1 text-[11px] text-muted">
        <a :href="photo.page" target="_blank" rel="noopener noreferrer" class="hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2">{{ PLACE_PHOTO_CREDIT(photo.credit, photo.license) }}</a>
      </figcaption>
    </figure>

    <div class="flex flex-col gap-3 p-3">
      <header>
        <h3 class="m-0 text-[17px] font-semibold leading-6 text-primary">{{ name }}</h3>
        <p class="m-0 text-[length:var(--text-small)] text-muted">{{ line }}</p>
        <p v-if="details?.now" class="m-0 mt-1 flex items-center gap-1.5 text-[length:var(--text-small)] font-medium text-primary" :title="PLACE_OPEN_NOTE" data-test="place-now">
          <span aria-hidden="true" :class="['h-2 w-2 flex-none rounded-full', details.now.open ? 'bg-state-success' : 'border border-text-muted']" />{{ openWords(details.now) }}
        </p>
      </header>

      <div class="flex flex-wrap gap-1.5">
        <BaseButton v-if="!saved" size="sm" icon="pin" :disabled="saving" data-test="place-save" @click="emit('save', name)">{{ PLACES_SAVE }}</BaseButton>
        <BaseButton v-else size="sm" variant="secondary" icon="edit" :aria-expanded="editing" data-test="place-edit" @click="editing = !editing">{{ PLACE_EDIT }}</BaseButton>
        <BaseButton size="sm" variant="secondary" icon="search" data-test="place-around" @click="emit('look')">{{ PLACE_AROUND }}</BaseButton>
        <BaseButton size="sm" variant="secondary" icon="chat" data-test="place-ask" @click="ask">{{ PLACE_ASK }}</BaseButton>
        <BaseButton size="sm" variant="secondary" icon="route" data-test="place-directions" @click="emit('directions')">{{ ROUTE_TITLE }}</BaseButton>
      </div>

      <PlaceWords v-if="saved && editing" :pin="saved" :groups="groups" :busy="saving" @save="change" @cancel="editing = false" />
      <div v-else-if="saved" class="flex items-start justify-between gap-2 rounded-[var(--radius-sm)] bg-surface-raised px-2.5 py-2">
        <p class="m-0 min-w-0 whitespace-pre-line break-words text-[length:var(--text-small)] text-secondary">{{ [saved.group, saved.note].filter(Boolean).join("\n") || "Saved" }}</p>
        <BaseButton size="sm" variant="ghost" icon="trash" icon-only :label="PLACE_UNSAVE" :disabled="saving" data-test="place-remove" @click="emit('remove')" />
      </div>

      <LoadingState v-if="busy" :label="PLACE_LOADING" :rows="4" />
      <ErrorState v-else-if="error" :title="PLACE_FAILED" :cause="error" :next="PLACES_FAILED_NEXT">
        <template #action><BaseButton size="sm" @click="read()">{{ PLACES_RETRY }}</BaseButton></template>
      </ErrorState>
      <template v-else-if="details">
        <div v-if="details.about" data-test="place-about">
          <p class="m-0 text-secondary">{{ details.about.text }}</p>
          <a :href="details.about.page" target="_blank" rel="noopener noreferrer" :class="[LINK, 'mt-1 text-[length:var(--text-small)]']">{{ PLACE_ARTICLE }}</a>
        </div>
        <section v-if="details.hours">
          <MicroLabel>{{ PLACE_HOURS }}</MicroLabel>
          <p v-for="h in hoursLines(details.hours)" :key="h" class="m-0 break-words text-[length:var(--text-small)] text-primary">{{ h }}</p>
        </section>
        <dl v-if="contact.length" class="m-0 flex flex-col gap-2">
          <div v-for="c in contact" :key="c.label"><dt><MicroLabel>{{ c.label }}</MicroLabel></dt><dd class="m-0 break-words text-[length:var(--text-small)] text-primary">{{ c.value }}</dd></div>
        </dl>
        <section v-if="details.facts?.length">
          <MicroLabel>{{ PLACE_FACTS }}</MicroLabel>
          <dl class="m-0 grid grid-cols-[fit-content(40%)_minmax(0,1fr)] gap-x-4 gap-y-0.5 text-[length:var(--text-small)]">
            <template v-for="f in details.facts" :key="f.label"><dt class="text-muted [overflow-wrap:anywhere]">{{ f.label }}</dt><dd class="m-0 break-words text-primary">{{ f.value }}</dd></template>
          </dl>
        </section>
        <p v-if="bare" class="m-0 text-[length:var(--text-small)] text-muted">{{ PLACE_BARE }}</p>
        <p v-if="details.note" class="m-0 text-[length:var(--text-small)] text-muted">{{ details.note }}</p>
      </template>

      <footer class="flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-hairline pt-2.5 text-[length:var(--text-small)]">
        <a v-if="details?.website" :href="details.website" target="_blank" rel="noopener noreferrer" :class="LINK" data-test="place-website"><Icon name="globe" size="xs" />{{ PLACE_WEBSITE }}</a>
        <a v-if="details?.menu" :href="details.menu" target="_blank" rel="noopener noreferrer" :class="LINK">{{ PLACE_MENU }}</a>
        <a v-if="osm" :href="osm" target="_blank" rel="noopener noreferrer" :class="LINK">{{ PLACES_OSM_LINK }}</a>
        <span v-if="details?.checked" class="w-full text-[11px] text-muted">{{ PLACE_CHECKED(details.checked) }}</span>
      </footer>
    </div>
  </article>
</template>
