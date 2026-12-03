<script setup lang="ts">
import { RouterLink } from 'vue-router'
import StatusTag from '../../common/display/StatusTag.vue'
import { CAPABILITY_STATUS_LABEL, CAPABILITY_STATUS_STATE } from '../../../constants/capabilities'
import { CAPABILITY_FIX_LABEL, capabilityFixRoute } from '../../../utils/capabilities'
import type { CapabilityItem } from '../../../types/capabilities'

// One area's lines: what, how it stands, and for a line that waits on the owner (or is off) the one sentence that says what to do, with
// a link to the place where it is done. Following the link is the owner's own step: nothing here widens anything. A ready line is a button
// that puts its sentence in the message box for the owner to send or finish; nothing is sent from here. A service line may offer more such
// sentences (its other reads, a panel from it), each worded by the server's code around the owner's own names.
defineProps<{ items: CapabilityItem[]; workspaceId: string }>()
const emit = defineEmits<{ navigate: []; use: [text: string] }>()
</script>

<template>
  <ul class="m-0 flex list-none flex-col p-0">
    <li v-for="item in items" :key="item.label" class="flex items-start justify-between gap-3 border-t border-hairline py-2.5 first:border-t-0" data-test="capability-item">
      <span class="flex min-w-0 flex-col gap-0.5">
        <button
          v-if="item.try"
          type="button"
          class="min-h-11 self-start text-left text-[length:var(--text-body)] text-primary underline decoration-dotted underline-offset-4 hover:decoration-solid focus-visible:outline-none focus-visible:ring-2"
          data-test="capability-use"
          @click="emit('use', item.try)"
        >{{ item.label }}</button>
        <span v-else class="text-[length:var(--text-body)] text-primary">{{ item.label }}</span>
        <span v-if="item.try" class="text-[length:var(--text-small)] text-muted" data-test="capability-try">Says: “{{ item.try.trim() }}”</span>
        <span v-if="item.status === 'ready' && item.more?.length" class="flex flex-wrap gap-x-3" data-test="capability-more">
          <button
            v-for="m in item.more"
            :key="m"
            type="button"
            class="min-h-11 text-left text-[length:var(--text-small)] text-accent-info-text underline decoration-dotted underline-offset-4 hover:decoration-solid focus-visible:outline-none focus-visible:ring-2"
            data-test="capability-more-use"
            @click="emit('use', m)"
          >{{ m }}</button>
        </span>
        <span v-if="item.detail" class="break-words font-mono text-[length:var(--text-micro)] text-faint">{{ item.detail }}</span>
        <span v-if="item.fix" class="text-[length:var(--text-small)] text-muted">{{ item.fix }}</span>
        <RouterLink
          v-if="item.fix_to"
          :to="capabilityFixRoute(item.fix_to, workspaceId)"
          class="inline-flex min-h-11 items-center self-start text-[length:var(--text-small)] text-accent-info-text underline-offset-2 hover:underline focus-visible:outline-none focus-visible:ring-2"
          data-test="capability-fix-link"
          @click="emit('navigate')"
        >{{ CAPABILITY_FIX_LABEL[item.fix_to] }}</RouterLink>
      </span>
      <StatusTag :state="CAPABILITY_STATUS_STATE[item.status]" :label="CAPABILITY_STATUS_LABEL[item.status]" class="flex-none" />
    </li>
  </ul>
</template>
