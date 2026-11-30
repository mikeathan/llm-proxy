<script setup lang="ts">
import { computed, onMounted, ref, toRef, watch } from "vue";
import { useWorkspaceGrants } from "../../../composables/assistant/useWorkspaceGrants";
import type { GrantMode } from "../../../types/grants";
import BaseButton from "../../common/buttons/BaseButton.vue";
import Callout from "../../common/feedback/Callout.vue";
import FormField from "../../common/forms/FormField.vue";
import SelectInput from "../../common/forms/SelectInput.vue";
import StatusTag from "../../common/display/StatusTag.vue";

// The folders the assistant may use besides its workspace (ADR-0094). Read by default; the owner chooses write. Adding one or turning read into
// write is previewed, then saved with the passphrase; removing one or turning write into read is immediate. The home folder itself, the
// system root, and the places that hold keys or this service's own data can never be granted, and the preview says so.
const props = defineProps<{ workspaceId: string }>();

const { grants, platform, moved, loading, busy, error, plan, load, previewAdd, add, allowChanges, makeReadOnly, remove, cancelPlan } =
  useWorkspaceGrants(toRef(props, "workspaceId"));

const path = ref("");
const mode = ref<GrantMode>("read");
const MODES = [
  { value: "read", label: "Read only" },
  { value: "write", label: "Read and change" },
];
const modeLabel = (m: GrantMode) => (m === "write" ? "Read and change" : "Read only");

const refusal = computed(() => plan.value?.verdicts.find((v) => v.refused)?.refused ?? "");
const canConfirm = computed(() => !!plan.value && !plan.value.refused && plan.value.verdicts.some((v) => v.change === "added"));

async function check() {
  if (path.value.trim()) await previewAdd(path.value, mode.value);
}
async function confirmAdd() {
  if (await add(path.value, mode.value)) path.value = "";
}

onMounted(load);
watch(() => props.workspaceId, load);
watch([path, mode], cancelPlan);
</script>

<template>
  <div class="flex flex-col gap-3" data-test="grants">
    <p class="m-0 max-w-[72ch] text-secondary">
      The assistant works in the workspace folder. A folder you add here, anywhere else on this computer, is one more place it may read, or read and change.
    </p>

    <Callout v-if="moved" tone="info" title="Your folder lists were moved">
      <p class="m-0">
        The two older lists of folders became this one list. Look the entries over: each is listed here, and anything that cannot be granted any more was dropped.
      </p>
      <ul v-if="moved.dropped.length" class="m-0 mt-1 list-disc pl-5">
        <li v-for="d in moved.dropped" :key="d.workspace + d.path"><span class="font-mono">{{ d.path }}</span> — {{ d.reason }}</li>
      </ul>
    </Callout>

    <p v-if="loading" class="m-0 text-muted">Loading the granted folders…</p>
    <ul v-else-if="grants.length" class="m-0 flex list-none flex-col gap-2 p-0">
      <li v-for="g in grants" :key="g.path" class="flex flex-wrap items-center gap-2" data-test="grant">
        <span class="min-w-0 flex-1 break-all font-mono text-[length:var(--text-small)]">{{ g.path }}</span>
        <StatusTag :state="g.mode === 'write' ? 'running' : 'neutral'" :label="modeLabel(g.mode)" />
        <BaseButton v-if="g.mode === 'write'" variant="ghost" size="sm" :disabled="busy" @click="makeReadOnly(g.path)">Make read only</BaseButton>
        <BaseButton v-else variant="ghost" size="sm" :disabled="busy" @click="allowChanges(g.path)">Allow changes</BaseButton>
        <BaseButton variant="ghost" size="sm" icon="trash" :disabled="busy" aria-label="Remove this folder" @click="remove(g.path)">Remove</BaseButton>
      </li>
    </ul>
    <p v-else class="m-0 text-muted">No folders besides the workspace.</p>

    <form class="flex flex-wrap items-end gap-2" @submit.prevent="check">
      <FormField label="Folder to add" class="min-w-[16rem] flex-1">
        <template #default="{ id }">
          <input
            :id="id"
            v-model="path"
            type="text"
            placeholder="/Users/you/projects/app"
            class="h-8 min-w-0 rounded-[var(--radius-md)] border border-control bg-canvas px-2 font-mono text-[length:var(--text-small)] text-primary focus-visible:outline-none focus-visible:ring-2"
          />
        </template>
      </FormField>
      <FormField label="What it may do">
        <template #default="{ id }">
          <SelectInput :id="id" v-model="mode" :options="MODES" label="What the assistant may do in this folder" />
        </template>
      </FormField>
      <BaseButton type="submit" variant="secondary" :disabled="busy || !path.trim()">Check</BaseButton>
    </form>

    <div v-if="plan" class="flex flex-col gap-2" data-test="grant-plan">
      <Callout v-if="refusal" tone="error" title="This folder cannot be granted">{{ refusal }}</Callout>
      <Callout v-else-if="canConfirm" tone="warning" title="Ready to add">
        <span class="font-mono">{{ plan.verdicts.find((v) => v.change === "added")?.path }}</span>
        for {{ mode === "write" ? "reading and changing" : "reading" }}. Saving asks for your passphrase.
        <template #actions>
          <BaseButton variant="primary" size="sm" :loading="busy" @click="confirmAdd">Add the folder</BaseButton>
          <BaseButton variant="ghost" size="sm" @click="cancelPlan">Cancel</BaseButton>
        </template>
      </Callout>
      <Callout v-else tone="info" title="Nothing to change">This folder is already in the list.</Callout>
    </div>

    <p v-if="platform" class="m-0 max-w-[72ch] text-[length:var(--text-small)] text-muted" data-test="grants-platform">{{ platform }}</p>
    <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ error }}</p>
  </div>
</template>
