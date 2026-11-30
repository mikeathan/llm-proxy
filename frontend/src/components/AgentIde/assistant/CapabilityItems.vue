<script setup lang="ts">
import { RouterLink } from 'vue-router'
import StatusTag from '../../common/display/StatusTag.vue'
import { CAPABILITY_STATUS_LABEL, CAPABILITY_STATUS_STATE } from '../../../constants/capabilities'
import { CAPABILITY_FIX_LABEL, capabilityFixRoute } from '../../../utils/capabilities'
import type { CapabilityItem } from '../../../types/capabilities'

// One area's lines: what, how it stands, and for a line that waits on the owner (or is off) the one sentence that says what to do, with
// a link to the place where it is done. Following the link is the owner's own step: nothing here widens anything.
defineProps<{ items: CapabilityItem[]; workspaceId: string }>()
const emit = defineEmits<{ navigate: [] }>()
</script>

<template>
  <ul class="m-0 flex list-none flex-col p-0">
    <li v-for="item in items" :key="item.label" class="flex items-start justify-between gap-3 border-t border-hairline py-2.5 first:border-t-0" data-test="capability-item">
      <span class="flex min-w-0 flex-col gap-0.5">
        <span class="text-[length:var(--text-body)] text-primary">{{ item.label }}</span>
        <span v-if="item.detail" class="break-words font-mono text-[length:var(--text-micro)] text-faint">{{ item.detail }}</span>
        <span v-if="item.fix" class="text-[length:var(--text-small)] text-muted">{{ item.fix }}</span>
        <span v-else-if="item.tool" class="font-mono text-[length:var(--text-micro)] text-faint">{{ item.tool }}</span>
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
