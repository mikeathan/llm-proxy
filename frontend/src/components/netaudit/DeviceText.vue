<script setup lang="ts">
import { computed } from "vue"
import DeviceLink from "./DeviceLink.vue"
import { deviceLabel } from "../../utils/netaudit/friendly"

// A ready sentence that says a device's address, with the address turned into the device's name and link. A sentence that does not say it is
// shown as it is, so nothing is lost when the wording changes.
const props = defineProps<{ text: string; device: string }>()
const parts = computed(() => {
  const said = deviceLabel(props.device)
  const at = props.text.lastIndexOf(said)
  return at < 0 ? null : { before: props.text.slice(0, at), after: props.text.slice(at + said.length) }
})
</script>

<template>
  <span><template v-if="parts">{{ parts.before }}<DeviceLink :device="device" />{{ parts.after }}</template><template v-else>{{ text }}</template></span>
</template>
