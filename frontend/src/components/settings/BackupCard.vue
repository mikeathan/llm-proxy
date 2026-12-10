<script setup lang="ts">
import { onMounted, ref } from "vue"
import Panel from "../common/layout/Panel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { useBackup } from "../../composables/settings/useBackup"
import { useConfirm } from "../../composables/ui/useConfirm"
import { formatAbsoluteTime } from "../../utils/format/time"
import {
  BACKUP_ACCEPT, BACKUP_CANCEL, BACKUP_DOWNLOAD, BACKUP_DOWNLOADING, BACKUP_INFO, BACKUP_LEAD, BACKUP_RESTART_NOW, BACKUP_RESTORE,
  BACKUP_TITLE, BACKUP_UPLOADING, restorePendingLine, restorePrompt,
} from "../../constants/storage"

// Settings · Storage · Backup: one line saying what a backup is, two actions, and a line only while a restore waits for its restart.
// What it holds and leaves out is behind the (i). Both actions ask for the passphrase again (the server's step-up); a restore also asks first.
const { busy, error, pending, loadPending, download, restore, restartNow, cancelPending } = useBackup()
const { confirm } = useConfirm()
const picker = ref<HTMLInputElement | null>(null)

async function onPicked(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = "" // the same file can be chosen again after a cancel
  if (!file || !(await confirm(restorePrompt(file.name)))) return
  await restore(file)
}

onMounted(loadPending)
</script>

<template>
  <Panel :title="BACKUP_TITLE" :info="BACKUP_INFO">
    <div class="flex flex-col gap-3" data-test="backup-card">
      <p class="m-0 text-[length:var(--text-small)] text-secondary">{{ BACKUP_LEAD }}</p>
      <div class="flex flex-wrap gap-2 max-sm:flex-col max-sm:items-stretch">
        <BaseButton variant="secondary" class-name="max-sm:!h-11" :loading="busy === 'download'" :disabled="busy !== null" data-test="backup-download" @click="download">
          {{ busy === 'download' ? BACKUP_DOWNLOADING : BACKUP_DOWNLOAD }}
        </BaseButton>
        <BaseButton variant="ghost" class-name="max-sm:!h-11" :loading="busy === 'restore'" :disabled="busy !== null" data-test="backup-restore" @click="picker?.click()">
          {{ busy === 'restore' ? BACKUP_UPLOADING : BACKUP_RESTORE }}
        </BaseButton>
        <input ref="picker" type="file" class="hidden" :accept="BACKUP_ACCEPT" data-test="backup-file" @change="onPicked" />
      </div>
      <div v-if="pending && busy === null" role="status" class="flex flex-col gap-2 border-t border-hairline/60 pt-3 sm:flex-row sm:items-center sm:gap-3" data-test="backup-pending">
        <span class="min-w-0 text-[length:var(--text-small)] text-secondary sm:flex-1">{{ restorePendingLine(formatAbsoluteTime(pending.created)) }}</span>
        <span class="flex gap-2">
          <BaseButton variant="secondary" size="sm" class-name="max-sm:!h-11" data-test="backup-restart" @click="restartNow">{{ BACKUP_RESTART_NOW }}</BaseButton>
          <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" data-test="backup-cancel" @click="cancelPending">{{ BACKUP_CANCEL }}</BaseButton>
        </span>
      </div>
      <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="backup-error">{{ error }}</p>
    </div>
  </Panel>
</template>
