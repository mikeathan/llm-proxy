<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue"
import BaseButton from "../../common/buttons/BaseButton.vue"
import LoadingState from "../../common/feedback/LoadingState.vue"
import PlacesMap from "../../places/PlacesMap.vue"
import { PlacesService } from "../../../services/places/placesService"
import { placeKey } from "../../../utils/places/geo"
import { formatDistance } from "../../../utils/format/distance"
import { toAroundMe } from "../../../router/routes"
import { PLACES_CARD_DISMISS, PLACES_CARD_GONE, PLACES_CARD_LABEL, PLACES_CARD_OPEN, PLACES_CARD_SHOW, PLACES_LOADING, placesFoundLine } from "../../../constants/places"
import type { MapScene, PlacesMapCard, PlacesResult } from "../../../types/places"

// The map under an answer about what is around. The answer names the places; this shows where they are. Only the newest card draws its map by itself
// (`open`), because each map holds a graphics context of the browser; an older one draws it when asked.
const props = defineProps<{ card: PlacesMapCard; open: boolean }>()
const emit = defineEmits<{ dismiss: [] }>()

const shown = ref(props.open)
watch(() => props.open, (open) => { shown.value = open })
const result = shallowRef<PlacesResult | null>(null)
const gone = ref(false)
const selected = ref<string | null>(null)

watch(shown, async (on) => {
  if (!on || result.value || gone.value) return
  try {
    result.value = await PlacesService.result(props.card.id)
  } catch {
    // The server keeps a map for a day and none over a restart; either way the way on is the same.
    gone.value = true
  }
}, { immediate: true })

const scene = computed<MapScene>(() => ({
  centre: result.value?.center ?? null, meters: result.value?.meters ?? 0, places: result.value?.places ?? [], saved: [], pin: null, selected: selected.value,
}))
const line = computed(() => (result.value ? placesFoundLine(result.value.what, result.value.total, result.value.places.length, formatDistance(result.value.meters)) : PLACES_CARD_LABEL))
const chosen = computed(() => result.value?.places.find((p, i) => placeKey(p, i) === selected.value) ?? null)
</script>

<template>
  <section class="flex flex-col overflow-hidden rounded-[var(--radius-md)] border border-strong bg-surface" role="group" :aria-label="PLACES_CARD_LABEL" data-test="places-map-card">
    <p v-if="gone" class="m-0 px-3 pt-3 text-secondary" data-test="places-card-gone">{{ PLACES_CARD_GONE }}</p>
    <template v-else-if="shown">
      <PlacesMap v-if="result" class="h-[280px]" :scene="scene" cooperative @select="selected = $event" />
      <LoadingState v-else class="p-3" :label="PLACES_LOADING" :rows="3" />
    </template>
    <div class="flex flex-wrap items-center gap-2 px-3 py-2">
      <p v-if="!gone" class="m-0 mr-auto min-w-0 text-[length:var(--text-small)] text-secondary" role="status">
        <template v-if="chosen"><span class="font-medium text-primary">{{ chosen.name || chosen.type }}</span>, {{ chosen.type }}, {{ formatDistance(chosen.meters) }} {{ chosen.direction }}</template>
        <template v-else>{{ line }}</template>
      </p>
      <BaseButton v-if="!shown && !gone" size="sm" variant="secondary" @click="shown = true">{{ PLACES_CARD_SHOW }}</BaseButton>
      <RouterLink v-if="!gone" :to="toAroundMe(card.id)" class="inline-flex items-center text-[length:var(--text-small)] text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11">{{ PLACES_CARD_OPEN }}</RouterLink>
      <BaseButton size="sm" variant="ghost" data-test="places-card-dismiss" @click="emit('dismiss')">{{ PLACES_CARD_DISMISS }}</BaseButton>
    </div>
  </section>
</template>
