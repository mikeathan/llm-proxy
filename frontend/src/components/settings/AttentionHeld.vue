<script setup lang="ts">
import { onMounted, ref } from "vue"
import StatusTag from "../common/display/StatusTag.vue"
import { AttentionService } from "../../services/attentionService"
import { formatAbsoluteTime } from "../../utils/format/time"
import { ATTENTION_HELD_NONE, ATTENTION_HELD_TITLE, attentionHeldCount, attentionHeldLead, attentionMutedLine } from "../../constants/attention"
import type { HeldList } from "../../types/attention"

// Settings · Attention: the messages the policy is holding for the digest, read-only, and a running /mute. Shown only while the policy is on and something waits or a mute runs; a read that
// fails shows nothing, because this list is an extra under rules that work without it. Read once when the page opens: the digest empties it.
const held = ref<HeldList | null>(null)

onMounted(async () => {
  try {
    held.value = await AttentionService.held()
  } catch {
    held.value = null
  }
})
</script>

<template>
  <section v-if="held && held.enabled && (held.items.length || held.muted_until)" class="mt-4 flex flex-col gap-2" data-test="attention-held" aria-labelledby="attention-held-title">
    <h3 id="attention-held-title" class="m-0 text-[length:var(--text-body)] font-semibold text-primary">{{ ATTENTION_HELD_TITLE }}</h3>
    <p v-if="held.muted_until" class="m-0 text-[length:var(--text-small)] text-muted" data-test="attention-muted">{{ attentionMutedLine(formatAbsoluteTime(held.muted_until)) }}</p>
    <p v-if="!held.items.length" class="m-0 text-[length:var(--text-small)] text-muted">{{ ATTENTION_HELD_NONE }}</p>
    <p v-else class="m-0 text-[length:var(--text-small)] text-muted">{{ attentionHeldLead(held.items.length, held.digest_at, Boolean(held.muted_until)) }}</p>
    <ul v-if="held.items.length" class="m-0 flex list-none flex-col divide-y divide-hairline p-0" aria-label="Held messages">
      <li v-for="(n, i) in held.items" :key="i" class="flex flex-col gap-1 py-2 first:pt-0 last:pb-0">
        <p class="m-0 line-clamp-3 whitespace-pre-line break-words text-primary">{{ n.body }}</p>
        <p class="m-0 flex flex-wrap items-center gap-x-2 font-mono text-[length:var(--text-small)] text-muted">
          <StatusTag state="neutral" :label="n.reason" />
          <span>{{ formatAbsoluteTime(n.held_at) }}</span>
          <span v-if="n.count > 1">{{ attentionHeldCount(n.count) }}</span>
        </p>
      </li>
    </ul>
  </section>
</template>
