<script setup lang="ts">
import { computed } from "vue"
import { RouterLink } from "vue-router"
import { toFinding, toNetwork } from "../../router/routes"
import { SSH_CHECK_MODULE_ID, SSH_FINDING_LINK, SSH_PASSWORD_CHECK, SSH_PREFIX, SSH_SKIPPED_NOTE, SSH_TURN_ON_LINK } from "../../constants/netaudit"
import { moduleElementId } from "../../constants/stacks"
import { sshLines } from "../../utils/netaudit/sshLogin"
import type { NetworkDevice, ScanFinding } from "../../types/netaudit"

// How each SSH server of one device lets people sign in. One that takes a password links to its problem (when the latest report has
// it), one not checked to the switch of the nightly check, so neither is a dead end.
const props = defineProps<{ device: NetworkDevice; problems?: readonly ScanFinding[] }>()

const lines = computed(() =>
  sshLines(props.device, props.problems).map((line) => ({
    ...line,
    finding: line.state === "passwords" || line.state === "keyboard_interactive" ? props.problems?.find((f) => f.check === SSH_PASSWORD_CHECK && f.port === line.port)?.key : undefined,
    unchecked: line.state === "unknown" || line.state === "unanswered",
  })),
)
const LINK = "inline-flex min-h-11 items-center text-accent-info-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 sm:min-h-7"
</script>

<template>
  <div v-if="lines.length" class="flex flex-col gap-1 text-[length:var(--text-small)] text-secondary" data-test="device-ssh">
    <p v-for="l in lines" :key="l.port" class="m-0 flex flex-wrap items-center gap-x-3" :data-state="l.state" data-test="device-ssh-line">
      <span class="min-w-0 break-words"><span class="font-semibold text-primary">{{ SSH_PREFIX(l.port) }}:</span> {{ l.text }}</span>
      <RouterLink v-if="l.finding" :to="toFinding(l.finding)" :class="LINK" data-test="ssh-finding-link">{{ SSH_FINDING_LINK }}</RouterLink>
      <RouterLink v-else-if="l.unchecked && !device.skip_ssh_check" :to="toNetwork('modules', `#${moduleElementId(SSH_CHECK_MODULE_ID)}`)" :class="LINK" data-test="ssh-settings-link">{{ SSH_TURN_ON_LINK }}</RouterLink>
    </p>
    <p v-if="device.skip_ssh_check" class="m-0 text-muted" data-test="ssh-skipped">{{ SSH_SKIPPED_NOTE }}</p>
  </div>
</template>
