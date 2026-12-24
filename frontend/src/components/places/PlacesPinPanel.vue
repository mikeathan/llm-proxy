<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { metersBetween } from "../../utils/places/geo"
import { formatDistance } from "../../utils/format/distance"
import { motionScroll } from "../../utils/motion"
import { PLACES_LOOK_HERE, PLACES_MAKE_START, PLACES_PIN, PLACES_PIN_NAME_LABEL, PLACES_REMOVE_PIN, PLACES_SAVE, ROUTE_TITLE } from "../../constants/places"
import type { GeoPoint } from "../../types/places"

// What a dropped pin is for: look around it, find the way there, keep it under a name, or make it the start point.
const props = defineProps<{ pin: GeoPoint; from: GeoPoint | null; busy: boolean }>()
const emit = defineEmits<{ look: []; save: [name: string]; start: [name: string]; remove: []; directions: [] }>()

const name = ref("")
const panel = ref<HTMLElement | null>(null)
// On a phone the list may be scrolled when the pin is dropped, and this stands above it.
const show = () => panel.value?.scrollIntoView?.({ block: "nearest", behavior: motionScroll("smooth") })
onMounted(show)
watch(() => props.pin, () => {
  name.value = ""
  show()
})
const away = computed(() => (props.from ? `${formatDistance(metersBetween(props.from, props.pin))} away` : ""))
</script>

<template>
  <section ref="panel" class="sm:max-lg:scroll-mb-20 sm:max-lg:scroll-mt-[calc(var(--map-height)+3.5rem)] flex flex-col gap-2.5 border-b border-strong bg-surface-raised p-3" :aria-label="PLACES_PIN" data-test="pin-panel">
    <div class="flex items-center gap-2">
      <p class="m-0 mr-auto flex items-baseline gap-2">
        <span class="font-medium text-primary">{{ PLACES_PIN }}</span>
        <span class="text-[length:var(--text-small)] text-muted">{{ away }}</span>
      </p>
      <BaseButton icon="close" icon-only size="sm" variant="ghost" :label="PLACES_REMOVE_PIN" @click="emit('remove')" />
    </div>
    <form class="flex gap-1.5" @submit.prevent="emit('save', name.trim())">
      <input
        v-model="name"
        type="text"
        maxlength="80"
        :aria-label="PLACES_PIN_NAME_LABEL"
        :placeholder="PLACES_PIN_NAME_LABEL"
        class="h-8 min-w-0 flex-1 rounded-[var(--radius-md)] border border-control bg-canvas px-2.5 text-[length:var(--text-small)] text-primary placeholder:text-faint focus-visible:outline-none focus-visible:ring-2 max-sm:h-11"
      />
      <BaseButton type="submit" variant="secondary" class-name="sm:!h-8" :disabled="busy || !name.trim()">{{ PLACES_SAVE }}</BaseButton>
    </form>
    <div class="flex flex-wrap gap-1.5">
      <BaseButton size="sm" :disabled="busy" @click="emit('look')">{{ PLACES_LOOK_HERE }}</BaseButton>
      <BaseButton size="sm" variant="secondary" icon="route" data-test="pin-directions" @click="emit('directions')">{{ ROUTE_TITLE }}</BaseButton>
      <BaseButton size="sm" variant="ghost" :disabled="busy" @click="emit('start', name.trim())">{{ PLACES_MAKE_START }}</BaseButton>
    </div>
  </section>
</template>
