<script setup lang="ts">
import type { AutomationRun } from "../../../types/dispatcher";
import { useConfirm } from "../../../composables/ui/useConfirm";
import { formatAbsoluteTime, formatDuration } from "../../../utils/format/time";
import { runTokensDetail } from "../../../utils/automation/runTokens";
import { automationTarget } from "../../../utils/runs/runTarget";
import { toWorkspace } from "../../../router/routes";
import AuditReport from "./AuditReport.vue";
import StatusTag from "../../common/display/StatusTag.vue";
import { runOutcomeTag } from "../../../utils/automation/runOutcome";
import { runReasonWords } from "../../../utils/runs/runReason";
import { RUN_REASON_LABEL } from "../../../constants/runs";
import RunWarnings from "../../common/display/RunWarnings.vue";
import IdChip from "../../common/display/IdChip.vue";
import CopyButton from "../../common/display/CopyButton.vue";
import MicroLabel from "../../common/display/MicroLabel.vue";
import BaseButton from "../../common/buttons/BaseButton.vue";
import ExecutionAuditTrail from "./ExecutionAuditTrail.vue";
import SavedReportLink from "./SavedReportLink.vue";

// One finished automation run: outcome, the event trail, its error and its
// report. Shown in a drawer (Activity, Automations) or a page panel
// (Workspaces); `embedded` drops the close button when the container has one.
// The automation and workspace names link to their pages; the error and the
// report can be copied.

const props = defineProps<{
  run: AutomationRun;
  embedded?: boolean;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "delete-run", run: AutomationRun): void;
  (e: "delete-automation-runs", automation: { name: string; workspace: string }): void;
}>();

const { confirm } = useConfirm();

async function handleDeleteRun() {
  const ok = await confirm({
    title: "Delete this run?",
    message: "The run and its artifacts (events, recordings, logs) are removed. This cannot be undone.",
    type: "error",
    confirmText: "Delete run",
  });
  if (ok) emit("delete-run", props.run);
}

async function handleClearRuns() {
  if (!props.run.workspace_id) return;
  const ok = await confirm({
    title: `Delete every run of ${props.run.automation_name}?`,
    message: "Every run directory for this automation is removed. This cannot be undone.",
    type: "error",
    confirmText: "Delete all runs",
  });
  if (ok) emit("delete-automation-runs", { name: props.run.automation_name, workspace: props.run.workspace_id });
}
</script>

<template>
  <article class="flex flex-col gap-4 p-4">
    <header class="flex flex-wrap items-start justify-between gap-3">
      <div class="flex min-w-0 flex-col gap-1">
        <h2 class="m-0 text-[length:var(--text-heading)] font-semibold text-primary">
          <RouterLink
            v-if="automationTarget(run)"
            :to="automationTarget(run)!"
            :aria-label="`Open automation ${run.automation_name}`"
            class="rounded-[var(--radius-sm)] underline-offset-2 hover:underline focus-visible:outline-none focus-visible:ring-2"
          >{{ run.automation_name }}</RouterLink>
          <template v-else>{{ run.automation_name }}</template>
        </h2>
        <span class="font-mono text-[length:var(--text-small)] text-muted">
          <RouterLink
            v-if="run.workspace_id"
            :to="toWorkspace(run.workspace_id)"
            :aria-label="`Open workspace ${run.workspace_id}`"
            class="rounded-[var(--radius-sm)] underline-offset-2 hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2"
          >{{ run.workspace_id }}</RouterLink>
          · finished {{ formatAbsoluteTime(run.timestamp) }}
        </span>
      </div>
      <BaseButton v-if="!embedded" variant="ghost" size="sm" icon="close" icon-only label="Close run" @click="emit('close')" />
    </header>

    <dl class="m-0 flex flex-wrap gap-px border border-hairline bg-border-hairline">
      <div class="flex flex-1 basis-[150px] flex-col gap-1.5 bg-surface p-3">
        <dt><MicroLabel>Status</MicroLabel></dt>
        <dd class="m-0"><StatusTag v-bind="runOutcomeTag(run)" /></dd>
      </div>
      <div class="flex flex-1 basis-[150px] flex-col gap-1.5 bg-surface p-3">
        <dt><MicroLabel>Duration</MicroLabel></dt>
        <dd class="m-0 font-mono tabular-nums text-primary">{{ formatDuration(run.duration_ms) }}</dd>
      </div>
      <div v-if="runTokensDetail(run.tokens)" class="flex flex-1 basis-[150px] flex-col gap-1.5 bg-surface p-3" data-test="run-tokens">
        <dt><MicroLabel>Tokens</MicroLabel></dt>
        <dd class="m-0 font-mono tabular-nums text-primary">{{ runTokensDetail(run.tokens) }}</dd>
      </div>
      <div class="flex flex-1 basis-[150px] flex-col gap-1.5 bg-surface p-3">
        <dt><MicroLabel>Model</MicroLabel></dt>
        <dd class="m-0 font-mono text-primary">{{ run.model || "default" }}</dd>
      </div>
      <div class="flex flex-1 basis-[150px] flex-col gap-1.5 bg-surface p-3">
        <dt><MicroLabel>Run</MicroLabel></dt>
        <dd class="m-0"><IdChip :id="run.id" /></dd>
      </div>
      <div v-if="run.reason" class="flex flex-1 basis-[150px] flex-col gap-1.5 bg-surface p-3" data-test="run-reason">
        <dt><MicroLabel>{{ RUN_REASON_LABEL }}</MicroLabel></dt>
        <dd class="m-0 text-primary">{{ runReasonWords(run.reason) }}</dd>
      </div>
    </dl>

    <ExecutionAuditTrail v-if="run.events?.length" :events="run.events" />

    <RunWarnings v-if="run.warnings?.length" :warnings="run.warnings" />

    <section v-if="run.error" class="flex flex-col gap-2">
      <span class="flex items-center justify-between gap-2">
        <MicroLabel>Final error</MicroLabel>
        <CopyButton :text="run.error" title="Copy error" />
      </span>
      <pre class="m-0 whitespace-pre-wrap break-words border border-state-error/40 bg-state-error/10 p-3 font-mono text-[length:var(--text-small)] text-state-error">{{ run.error }}</pre>
    </section>

    <section v-if="run.output" class="flex flex-col gap-2">
      <span class="flex items-center justify-between gap-2">
        <MicroLabel>Final report</MicroLabel>
        <CopyButton :text="run.output" title="Copy report" />
      </span>
      <p v-if="run.report_path && run.workspace_id" class="m-0 flex flex-wrap items-baseline gap-2 text-[length:var(--text-small)] text-muted">
        Saved as <SavedReportLink :workspace-id="run.workspace_id" :path="run.report_path" />
      </p>
      <div class="border border-hairline bg-canvas p-3">
        <AuditReport :content="run.output" />
      </div>
    </section>

    <!-- Deleting comes after the result it would delete. -->
    <footer class="flex flex-wrap items-center gap-2 border-t border-hairline pt-4">
      <BaseButton variant="danger" size="sm" icon="trash" @click="handleDeleteRun">Delete run</BaseButton>
      <BaseButton v-if="run.workspace_id" variant="ghost" size="sm" @click="handleClearRuns">Clear all runs</BaseButton>
    </footer>
  </article>
</template>
