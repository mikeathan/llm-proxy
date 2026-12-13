<script setup lang="ts">
import { computed, ref } from "vue"
import FormField from "../common/forms/FormField.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { GOAL_DAYS_CHOICES, GOAL_DAYS_DEFAULT, GOAL_EVERY_CHOICES, GOAL_EVERY_DEFAULT, GOAL_FIELD_MAX, GOAL_TITLE_MAX } from "../../constants/goals"
import type { GoalDraft } from "../../types/goals"
import type { ChoiceOption } from "../../types/ui"

// Make a goal: what the owner wants to be true, how they will know it is done, any limits, which workspace works at it, how often to look and when to stop.
// Only the outcome is needed. The goal gets the tools an unattended run of the workspace is offered, so there is nothing about access to choose here.
// The owner shows the server's reason in `error` when it refuses.
// `outcome` pre-fills the first box (a chat handed it over: "make this a goal"); the owner reads and changes it before starting.
const props = defineProps<{ workspaces: ChoiceOption[]; workspace: string; saving: boolean; error: string; outcome?: string }>()
const emit = defineEmits<{ (e: "save", draft: GoalDraft): void; (e: "cancel"): void }>()

const outcome = ref(props.outcome ?? "")
const title = ref("")
const successCheck = ref("")
const constraints = ref("")
const workspace = ref(props.workspace || props.workspaces[0]?.value || "")
const every = ref(GOAL_EVERY_DEFAULT)
const days = ref(GOAL_DAYS_DEFAULT)

const canSave = computed(() => !props.saving && outcome.value.trim() !== "" && workspace.value !== "")

function submit() {
  if (!canSave.value) return
  emit("save", {
    workspace: workspace.value, title: title.value.trim(), outcome: outcome.value.trim(), success_check: successCheck.value.trim(),
    constraints: constraints.value.trim(), check_every_hours: Number(every.value), days: Number(days.value),
  })
}
</script>

<template>
  <form class="flex flex-col gap-4" data-test="goal-form" @submit.prevent="submit">
    <FormField label="What do you want?" hint="In your own words: what should be true when it is done.">
      <template #default="{ id, describedBy }">
        <textarea :id="id" v-model="outcome" :aria-describedby="describedBy" rows="3" :maxlength="GOAL_FIELD_MAX" required class="form-control" data-test="goal-outcome"></textarea>
      </template>
    </FormField>

    <FormField label="How will you know it is done?" hint="Optional. For example “a flat under €1,200 with two rooms”.">
      <template #default="{ id, describedBy }">
        <textarea :id="id" v-model="successCheck" :aria-describedby="describedBy" rows="2" :maxlength="GOAL_FIELD_MAX" class="form-control"></textarea>
      </template>
    </FormField>

    <FormField label="Limits and preferences" hint="Optional. Budget, places, things to avoid.">
      <template #default="{ id, describedBy }">
        <textarea :id="id" v-model="constraints" :aria-describedby="describedBy" rows="2" :maxlength="GOAL_FIELD_MAX" class="form-control"></textarea>
      </template>
    </FormField>

    <FormField label="Short name" hint="Optional. Shown in the list; it uses the start of your goal if left empty.">
      <template #default="{ id, describedBy }">
        <input :id="id" v-model="title" :aria-describedby="describedBy" type="text" :maxlength="GOAL_TITLE_MAX" class="form-control" />
      </template>
    </FormField>

    <div class="grid grid-cols-1 gap-4 sm:grid-cols-3">
      <FormField v-if="workspaces.length > 1" label="Workspace">
        <template #default="{ id }">
          <SelectInput :id="id" v-model="workspace" :options="workspaces" label="Workspace" class="min-h-11 sm:min-h-8" />
        </template>
      </FormField>
      <FormField label="Look">
        <template #default="{ id }">
          <SelectInput :id="id" v-model="every" :options="GOAL_EVERY_CHOICES" label="How often to look" class="min-h-11 sm:min-h-8" />
        </template>
      </FormField>
      <FormField label="Stop">
        <template #default="{ id }">
          <SelectInput :id="id" v-model="days" :options="GOAL_DAYS_CHOICES" label="When to stop" class="min-h-11 sm:min-h-8" />
        </template>
      </FormField>
    </div>

    <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="goal-form-error">{{ error }}</p>

    <div class="flex flex-wrap gap-2">
      <BaseButton type="submit" size="sm" class-name="max-sm:!h-11" :disabled="!canSave" :loading="saving">Start goal</BaseButton>
      <BaseButton variant="secondary" size="sm" class-name="max-sm:!h-11" @click="emit('cancel')">Cancel</BaseButton>
    </div>
  </form>
</template>
