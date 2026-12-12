<script setup lang="ts">
import { computed } from "vue"
import { useAttentionHeld } from "../../composables/reminders/useAttentionHeld"
import { formatAbsoluteTime } from "../../utils/format/time"
import { ATTENTION_GLANCE_LINK, attentionGlanceText } from "../../constants/attention"
import { toSettings } from "../../router/routes"

// One quiet line on the Reminders page: the quiet hours the clock is inside, a running /mute and how many messages the attention policy is holding.
// Nothing at all while the policy is off, or none of them applies, or the read failed.
const { held } = useAttentionHeld()
const text = computed(() => {
  const h = held.value
  if (!h || !h.enabled || (!h.muted_until && !h.quiet_until && !h.items.length)) return ""
  return attentionGlanceText(h.muted_until ? formatAbsoluteTime(h.muted_until) : undefined, h.items.length, h.quiet_until ? formatAbsoluteTime(h.quiet_until) : undefined)
})
</script>

<template>
  <p v-if="text" class="m-0 flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[length:var(--text-small)] text-muted" data-test="attention-glance">
    <span>{{ text }}</span>
    <RouterLink :to="toSettings('memory')" class="whitespace-nowrap underline underline-offset-2 hover:text-primary">{{ ATTENTION_GLANCE_LINK }}</RouterLink>
  </p>
</template>
