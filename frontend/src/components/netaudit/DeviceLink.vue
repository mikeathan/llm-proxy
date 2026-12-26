<script setup lang="ts">
import { computed, inject } from "vue"
import { RouterLink } from "vue-router"
import { DEVICE_DIRECTORY_INJECTION } from "../../composables/netaudit/useDeviceNames"
import { DEVICE_LINK_LABEL } from "../../constants/netaudit"
import { deviceRef } from "../../utils/netaudit/deviceRef"
import type { DeviceRef } from "../../types/netaudit"

// A device by name, linked to its own row, wherever a page mentions one. The card provides who is who (DEVICE_DIRECTORY_INJECTION) or hands the
// device over ready (`of`); a device with no row of its own is named without a link, unless `any` asks for the next best place (its problems).
const props = defineProps<{ device?: string; of?: DeviceRef; address?: boolean; any?: boolean }>()
const directory = inject(DEVICE_DIRECTORY_INJECTION, null)
const target = computed<DeviceRef>(() => props.of ?? directory?.refOf(props.device ?? "") ?? deviceRef(props.device ?? "", [], {}))
const hasRow = computed(() => target.value.to?.query && "host" in target.value.to.query)
const to = computed(() => (hasRow.value || props.any ? target.value.to : null))
</script>

<template>
  <span class="inline-flex min-w-0 flex-wrap items-baseline gap-x-2">
    <RouterLink
      v-if="to" :to="to" :aria-label="hasRow ? DEVICE_LINK_LABEL(target.label) : undefined" data-test="device-link"
      class="relative min-w-0 break-words underline decoration-hairline underline-offset-4 before:absolute before:-inset-x-1 before:-inset-y-3 before:content-[''] hover:text-accent-info-text focus-visible:outline-none focus-visible:ring-2 sm:before:-inset-y-1"
    >{{ target.label }}</RouterLink>
    <span v-else class="min-w-0 break-words">{{ target.label }}</span>
    <span v-if="address && target.address" class="font-mono text-[length:var(--text-small)] font-normal text-muted">{{ target.address }}</span>
  </span>
</template>
