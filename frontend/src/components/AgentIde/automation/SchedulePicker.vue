<script setup lang="ts">
import { computed, ref, watch } from "vue"
import type { TriggerType } from "../../../types/automation"
import type { AfterOutcome, EveryUnit, Schedule, ScheduleKind, TriggerValue, Weekday } from "../../../types/schedule"
import { DEFAULT_WATCH_EVERY, MAX_MONTH_DAY, describeSchedule, fromTrigger, toTrigger } from "../../../utils/automation/schedule"
import { formatRunTime } from "../../../utils/automation/runTime"
import { useSchedulePreview } from "../../../composables/automation/useSchedulePreview"
import FormField from "../../common/forms/FormField.vue"

// When an automation runs, chosen the way a person says it ("every weekday at
// 7:00") instead of written as cron. The picker owns the type/value pair the
// backend stores; a schedule it has no preset for stays as typed under
// "Custom". The next runs come from the server, in the server's own time zone.
// Three choices are not clocks but events: after another automation of the workspace, when a file arrives in a folder
// of it, and when a web page changes (its `every` is how often the page is looked at).

// `kinds` narrows the "Runs" choices (a reminder has no manual or every-few-minutes);
// `preview` off skips the server's next-runs check, which is in server time;
// `label` names the choice ("Runs" for an automation, "Repeats" for a reminder).
const props = withDefaults(defineProps<{ type: TriggerType; value: string; every?: string; kinds?: ScheduleKind[]; preview?: boolean; label?: string }>(), {
  every: "",
  kinds: undefined,
  preview: true,
  label: "Runs",
})
const emit = defineEmits<{
  (e: "update:trigger", trigger: TriggerValue): void
  // The server's reason when it says the schedule is not valid; empty otherwise, so the owner can hold back a save.
  (e: "update:error", message: string): void
}>()

const DEFAULT_TIME = "07:00"
const DEFAULT_EVERY = 1
const DEFAULT_GLOB = "inbox/*"
const KIND_OPTIONS: { value: ScheduleKind; label: string }[] = [
  { value: "manual", label: "Manual only" },
  { value: "every", label: "Every few minutes or hours" },
  { value: "daily", label: "Every day" },
  { value: "weekdays", label: "Every weekday" },
  { value: "weekly", label: "Certain days of the week" },
  { value: "monthly", label: "Once a month" },
  { value: "after", label: "After another automation" },
  { value: "file", label: "When a file arrives" },
  { value: "watch", label: "When a web page changes" },
  { value: "custom", label: "Custom (cron)" },
]
const OUTCOME_OPTIONS: { value: AfterOutcome; label: string }[] = [
  { value: "completed", label: "completes" },
  { value: "failed", label: "fails" },
  { value: "any", label: "finishes either way" },
]
const WATCH_EVERY_OPTIONS = [
  { value: "5m", label: "5 minutes" },
  { value: "15m", label: "15 minutes" },
  { value: "30m", label: "30 minutes" },
  { value: "1h", label: "hour" },
  { value: "6h", label: "6 hours" },
  { value: "24h", label: "day" },
]
const UNIT_OPTIONS: { value: EveryUnit; label: string }[] = [
  { value: "minutes", label: "minutes" },
  { value: "hours", label: "hours" },
]
// Monday first, as a calendar reads; values are cron weekdays.
const WEEK: { day: Weekday; short: string; name: string }[] = [
  { day: 1, short: "Mon", name: "Monday" },
  { day: 2, short: "Tue", name: "Tuesday" },
  { day: 3, short: "Wed", name: "Wednesday" },
  { day: 4, short: "Thu", name: "Thursday" },
  { day: 5, short: "Fri", name: "Friday" },
  { day: 6, short: "Sat", name: "Saturday" },
  { day: 0, short: "Sun", name: "Sunday" },
]
const MONTH_DAYS = Array.from({ length: MAX_MONTH_DAY }, (_, i) => i + 1)
const CRON_FIELD = { label: "Cron expression", hint: "Five fields: minute hour day month weekday, e.g. 0 7 * * 1-5.", placeholder: "0 7 * * 1-5" }
const INTERVAL_FIELD = { label: "Interval", hint: "A duration such as 30s or 1h30m.", placeholder: "30s" }

const schedule = ref<Schedule>(fromTrigger(props.type, props.value, props.every))

const trigger = computed(() => toTrigger(schedule.value))

// The owner changes the trigger when another automation is opened for edit.
// An echo of what this picker just wrote is already what it shows.
watch(
  () => [props.type, props.value, props.every] as const,
  ([type, value, every]) => {
    if (trigger.value.type !== type || trigger.value.value !== value) schedule.value = fromTrigger(type, value, every)
  },
)

function update(next: Schedule) {
  schedule.value = next
  emit("update:trigger", toTrigger(next))
}

const timeOf = (s: Schedule): string => ("time" in s ? s.time : DEFAULT_TIME)

function scheduleOfKind(kind: ScheduleKind): Schedule {
  const time = timeOf(schedule.value)
  switch (kind) {
    case "manual":
      return { kind }
    case "every":
      return { kind, n: DEFAULT_EVERY, unit: "hours" }
    case "daily":
    case "weekdays":
      return { kind, time }
    case "weekly":
      return { kind, days: [1], time }
    case "monthly":
      return { kind, day: 1, time }
    case "after":
      return { kind, automation: "", outcome: "completed" }
    case "file":
      return { kind, glob: DEFAULT_GLOB }
    case "watch":
      return { kind, url: "", every: DEFAULT_WATCH_EVERY }
    case "custom": {
      // What the current schedule wrote becomes the text to edit.
      const { type, value } = trigger.value
      return { kind, type: type === "interval" ? "interval" : "cron", value }
    }
  }
}

const kind = computed({
  get: () => schedule.value.kind,
  set: (next: ScheduleKind) => update(scheduleOfKind(next)),
})

function patch(change: Partial<Schedule>) {
  update({ ...schedule.value, ...change } as Schedule)
}

const asEvery = computed(() => (schedule.value.kind === "every" ? schedule.value : null))
const asWeekly = computed(() => (schedule.value.kind === "weekly" ? schedule.value : null))
const asMonthly = computed(() => (schedule.value.kind === "monthly" ? schedule.value : null))
const asCustom = computed(() => (schedule.value.kind === "custom" ? schedule.value : null))
const asAfter = computed(() => (schedule.value.kind === "after" ? schedule.value : null))
const asFile = computed(() => (schedule.value.kind === "file" ? schedule.value : null))
const asWatch = computed(() => (schedule.value.kind === "watch" ? schedule.value : null))
const hasTime = computed(() => ["daily", "weekdays", "weekly", "monthly"].includes(schedule.value.kind))

function toggleDay(day: Weekday, on: boolean) {
  const current = asWeekly.value?.days ?? []
  patch({ days: on ? [...current, day] : current.filter((d) => d !== day) } as Partial<Schedule>)
}

const NO_PREVIEW: TriggerValue = { type: "manual", value: "" }
const { preview, failed } = useSchedulePreview(() => (props.preview ? trigger.value : NO_PREVIEW))
const kindOptions = computed(() => (props.kinds ? KIND_OPTIONS.filter((opt) => props.kinds?.includes(opt.value)) : KIND_OPTIONS))
const INVALID_FALLBACK = "The schedule is not valid."
watch(
  () => (preview.value && !preview.value.valid ? preview.value.error || INVALID_FALLBACK : ""),
  (message) => emit("update:error", message),
  { immediate: true },
)
const customField = computed(() => (asCustom.value?.type === "interval" ? INTERVAL_FIELD : CRON_FIELD))
const description = computed(() => describeSchedule(schedule.value))
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap items-end gap-3">
      <FormField :label="label">
        <template #default="{ id }">
          <select :id="id" v-model="kind" data-test="kind" class="form-control min-w-[16rem]">
            <option v-for="opt in kindOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
          </select>
        </template>
      </FormField>

      <template v-if="asEvery">
        <FormField label="Every">
          <template #default="{ id }">
            <input
              :id="id"
              :value="asEvery.n"
              type="number"
              min="1"
              class="form-control w-24"
              @input="patch({ n: ($event.target as HTMLInputElement).valueAsNumber } as Partial<Schedule>)"
            />
          </template>
        </FormField>
        <FormField label="Unit">
          <template #default="{ id }">
            <select :id="id" :value="asEvery.unit" data-test="unit" class="form-control w-32" @change="patch({ unit: ($event.target as HTMLSelectElement).value } as Partial<Schedule>)">
              <option v-for="opt in UNIT_OPTIONS" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
            </select>
          </template>
        </FormField>
      </template>

      <FormField v-if="asMonthly" label="Day of the month" :hint="`Up to the ${MAX_MONTH_DAY}th, so every month has it.`">
        <template #default="{ id, describedBy }">
          <select :id="id" :value="asMonthly.day" :aria-describedby="describedBy" data-test="month-day" class="form-control w-24" @change="patch({ day: Number(($event.target as HTMLSelectElement).value) } as Partial<Schedule>)">
            <option v-for="d in MONTH_DAYS" :key="d" :value="d">{{ d }}</option>
          </select>
        </template>
      </FormField>

      <FormField v-if="hasTime" label="At">
        <template #default="{ id }">
          <input :id="id" :value="'time' in schedule ? schedule.time : ''" type="time" required class="form-control w-32" @input="patch({ time: ($event.target as HTMLInputElement).value } as Partial<Schedule>)" />
        </template>
      </FormField>
    </div>

    <div v-if="asAfter" class="flex flex-wrap items-end gap-3">
      <FormField label="Automation" hint="The name of an automation in this workspace.">
        <template #default="{ id, describedBy }">
          <input :id="id" :value="asAfter.automation" :aria-describedby="describedBy" data-test="after-name" placeholder="nightly-report" class="form-control min-w-[14rem] font-mono text-[length:var(--text-small)]" @input="patch({ automation: ($event.target as HTMLInputElement).value } as Partial<Schedule>)" />
        </template>
      </FormField>
      <FormField label="When it">
        <template #default="{ id }">
          <select :id="id" :value="asAfter.outcome" data-test="after-outcome" class="form-control min-w-[12rem]" @change="patch({ outcome: ($event.target as HTMLSelectElement).value } as Partial<Schedule>)">
            <option v-for="opt in OUTCOME_OPTIONS" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
          </select>
        </template>
      </FormField>
    </div>

    <FormField v-if="asFile" label="Folder and files" hint="A folder of this workspace and a name pattern, like inbox/*.pdf. Each file is moved to done/ when its run ends, or to failed/ if the run fails.">
      <template #default="{ id, describedBy }">
        <input :id="id" :value="asFile.glob" :aria-describedby="describedBy" data-test="file-glob" placeholder="inbox/*.pdf" class="form-control font-mono text-[length:var(--text-small)]" @input="patch({ glob: ($event.target as HTMLInputElement).value } as Partial<Schedule>)" />
      </template>
    </FormField>

    <div v-if="asWatch" class="flex flex-wrap items-end gap-3">
      <FormField label="Page address" hint="An https address. It is looked at without the model; a run starts only when the page differs from the last look.">
        <template #default="{ id, describedBy }">
          <input :id="id" :value="asWatch.url" :aria-describedby="describedBy" data-test="watch-url" type="url" placeholder="https://example.com/changelog" class="form-control min-w-[18rem] font-mono text-[length:var(--text-small)]" @input="patch({ url: ($event.target as HTMLInputElement).value } as Partial<Schedule>)" />
        </template>
      </FormField>
      <FormField label="Look every">
        <template #default="{ id }">
          <select :id="id" :value="asWatch.every" data-test="watch-every" class="form-control w-36" @change="patch({ every: ($event.target as HTMLSelectElement).value } as Partial<Schedule>)">
            <option v-for="opt in WATCH_EVERY_OPTIONS" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
          </select>
        </template>
      </FormField>
    </div>

    <fieldset v-if="asWeekly" class="m-0 flex min-w-0 flex-wrap gap-2 border-0 p-0">
      <legend class="mb-1.5 p-0 text-[length:var(--text-small)] font-medium text-secondary">On</legend>
      <label
        v-for="d in WEEK"
        :key="d.day"
        class="inline-flex h-7 max-sm:h-11 cursor-pointer items-center gap-1.5 rounded-[var(--radius-md)] border border-control px-2.5 font-mono text-[length:var(--text-small)] text-secondary"
      >
        <input type="checkbox" :aria-label="d.name" :checked="asWeekly.days.includes(d.day)" @change="toggleDay(d.day, ($event.target as HTMLInputElement).checked)" />
        {{ d.short }}
      </label>
    </fieldset>

    <FormField v-if="asCustom" :label="customField.label" :hint="customField.hint">
      <template #default="{ id, describedBy }">
        <input
          :id="id"
          :value="asCustom.value"
          :aria-describedby="describedBy"
          data-test="custom"
            :placeholder="customField.placeholder"
          class="form-control font-mono text-[length:var(--text-small)]"
          @input="patch({ value: ($event.target as HTMLInputElement).value } as Partial<Schedule>)"
        />
      </template>
    </FormField>

    <div data-test="readout" class="flex flex-col gap-1 text-[length:var(--text-small)]">
      <p class="m-0 text-secondary">{{ description }}</p>
      <p v-if="preview && !preview.valid" role="alert" class="m-0 text-state-error">{{ preview.error }}</p>
      <template v-else-if="preview && preview.next_runs.length">
        <p class="m-0 text-muted">Next: {{ preview.next_runs.map(formatRunTime).join(" · ") }}</p>
        <p class="m-0 text-faint">Times are in server time, {{ preview.timezone }}.</p>
      </template>
      <p v-else-if="failed" class="m-0 text-faint">The schedule could not be checked with the server.</p>
    </div>
  </div>
</template>
