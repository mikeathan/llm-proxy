import { computed, type Ref } from 'vue'
import { useModels } from '../models/useModels'
import { useProviders } from '../models/useProviders'
import { usePersistedState } from '../ui/usePersistedState'
import { chatModelOptions, chosenModel, DEFAULT_MODEL_VALUE } from '../../utils/assistant/modelChoice'

const STORAGE_KEY = 'assistant-model'
const STORAGE_VERSION = 1

// The model the operator picked for the assistant, kept in this browser. One choice
// for every chat on the page (the Assistant page and the ask panel), so they agree.
let stored: ReturnType<typeof usePersistedState<string>> | undefined

/** A model choice that is kept in this browser under its own name. */
export const storedModel = (key: string): Ref<string> =>
  usePersistedState<string>(key, { version: STORAGE_VERSION, parse: (data) => (typeof data === 'string' ? data : null), fallback: DEFAULT_MODEL_VALUE })

export function useAssistantModel() {
  stored ??= storedModel(STORAGE_KEY)
  return useModelChoice(stored)
}

/** The models there are to choose from, and the one chosen. */
export function useModelChoice(stored: Ref<string>) {
  const { models, state } = useModels()
  // Provider names come from the manifests; the call is a no-op once they are loaded.
  const { getLabel, fetchManifests } = useProviders()
  void fetchManifests()

  const names = computed(() => models.value.map((m) => m.name))
  const options = computed(() => chatModelOptions(models.value, state.value?.config?.primary_model ?? '', getLabel))
  // A removed model must not be sent: the server would refuse the message.
  const model = computed({
    get: () => chosenModel(stored.value, names.value),
    set: (value: string) => { stored.value = value },
  })

  const primary = computed(() => state.value?.config?.primary_model ?? '')

  return { model, options, primary }
}
