<script setup lang="ts">
import { useRouter } from "vue-router"
import BaseButton from "../../common/buttons/BaseButton.vue"
import { useSourceDraftHandoff } from "../../../composables/agents/useSourceDraftHandoff"
import { readLine } from "../../../domain/sources"
import { toAgentsTools } from "../../../router/routes"
import type { SourceDraftCard } from "../../../types/panels"

// An HTTP source the assistant drafted. Everything on it is the tool's checked entry, shown as text. It holds no key: "Set it up" opens the
// form on Agents · Tools filled in, where the owner checks the address, types the key, tests each read and saves it with the passphrase.
// The host is shown in full, because a drafted address is where the owner's key would go (ADR-0098).
const props = defineProps<{ card: SourceDraftCard }>()
const emit = defineEmits<{ dismiss: [] }>()
const router = useRouter()
const handoff = useSourceDraftHandoff()

function setUp() {
  handoff.hand(props.card.source)
  emit("dismiss")
  void router.push(toAgentsTools("sources", "new"))
}
</script>

<template>
  <section class="source-draft" role="group" aria-label="HTTP source draft" data-test="source-draft-card">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)] text-state-running">
      {{ card.source.changes ? "Change to a source · not saved yet" : "HTTP source draft · not saved yet" }}
    </p>
    <p class="m-0 flex flex-wrap items-baseline gap-2">
      <span class="font-mono font-semibold text-primary">{{ card.source.name }}</span>
      <span class="font-mono text-secondary break-all" data-test="source-draft-host">{{ card.source.url }}</span>
    </p>
    <p v-if="card.source.about" class="m-0 text-secondary break-words">{{ card.source.about }}</p>
    <ul class="m-0 flex list-none flex-col gap-1 p-0 text-[length:var(--text-small)]" data-test="source-draft-reads">
      <li v-for="r in card.source.reads" :key="r.name" class="flex flex-wrap gap-x-2">
        <span class="font-mono text-primary break-all">{{ readLine(r) }}</span>
        <span class="font-mono text-muted break-all">GET {{ r.path }}</span>
      </li>
    </ul>
    <p class="m-0 text-secondary">Check that <span class="font-mono text-primary">{{ card.source.host }}</span> is yours: your key goes there. You type the key in the form, test it, and save it; the assistant never sees it.</p>
    <div class="flex flex-wrap gap-2">
      <BaseButton variant="primary" size="sm" class-name="min-h-11" data-test="source-draft-open" @click="setUp">Set it up</BaseButton>
      <BaseButton variant="ghost" size="sm" class-name="min-h-11" data-test="source-draft-dismiss" @click="emit('dismiss')">Not now</BaseButton>
    </div>
  </section>
</template>

<style scoped>
.source-draft { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
</style>
