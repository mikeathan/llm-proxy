import { ref, computed, watch, onMounted } from 'vue'
import { useModels } from '../models/useModels'
import { useConfirm } from '../ui/useConfirm'
import {
  getDefaultModelSettings,
  deriveModelName,
  uniqueModelName,
  createEmptyModelForm,
  isLocalEndpoint,
  loopStrategyOptions as buildLoopStrategyOptions,
} from '../../utils/model/modelUtils'
import { errorMessage } from '../../utils/errors'
import type { ModelForm } from '../../types/model'
import type { APIKeyItem, ProviderType } from '../../types/admin'
import type { AvailableModel, Model, ProviderModelInfo, WorkloadClass } from '../../types/model'
import { DEFAULT_CONFIG } from '../models/useConfig'

// Numeric per-model tuning fields where a stored 0 means "unset = default".
// Port, strings and booleans are deliberately not listed.
const NUMERIC_TUNING_FIELDS = [
  'temperature',
  'max_steps',
  'context_budget',
  'max_tokens',
  'reasoning_budget',
  'timeout_minutes',
  'tool_timeout_seconds',
  'filesystem_tool_timeout_seconds',
  'max_plan_duration_minutes',
  'max_plan_steps',
  'guardrail_timeout_seconds',
  'guardrail_approval_timeout_seconds',
] as const

export function useProviderModels(
  props: {
    provider: ProviderType
    apiKeys: APIKeyItem[]
    models: Model[]
    availableModels?: AvailableModel[]
  },
  emit: (event: 'refresh') => void,
) {
  const {
    state,
    addModel,
    updateModel,
    removeModel,
    removeAllModels,
    fetchProviderModels,
  } = useModels()
  const { confirm } = useConfirm()

  const agentDefaults = computed(() => {
    const pd = state.value?.config?.provider_defaults?.[props.provider]
    if (pd) return pd
    return state.value?.config?.agent_defaults ?? DEFAULT_CONFIG.agent_defaults
  })

  // Backend-driven loop-strategy option list for the tuning dropdown
  // (config.loop_strategy_options from the strategy registry). Falls back to the
  // three known values when the backend hasn't surfaced a list.
  const loopStrategyOptions = computed(() =>
    buildLoopStrategyOptions(state.value?.config?.loop_strategy_options),
  )

  /** The engine's default arguments, which a local model without its own runs with. */
  const engineArgs = computed<string[]>(() => state.value?.config?.providers?.local?.default_args ?? [])

  const providerModels = ref<ProviderModelInfo[]>([])
  const isLoadingModels = ref(false)
  // Why the provider's model list could not be read, and why the last save was refused.
  const listError = ref('')
  const saveError = ref('')
  const isSaving = ref(false)
  const editingModel = ref<Partial<Model> | null>(null)
  const isAddingNew = ref(false)
  const modelForm = ref<ModelForm>(createEmptyModelForm(props.provider, props.models, agentDefaults.value))
  const filterText = ref('')
  const lastDerivedName = ref('')

  // Provisional workload class for an UNSAVED model, derived from the selected
  // credential's base_url (a loopback endpoint means the model will serve
  // locally even under a cloud provider slug). The backend remains
  // authoritative after save; this only prevents the add form from showing
  // cloud-only controls for a model that will be classified local.
  const addFormWorkload = computed<WorkloadClass>(() => {
    if (props.provider === 'local') return 'local'
    const key = props.apiKeys.find(
      (k) => k.name === modelForm.value.key || k.id === modelForm.value.key,
    )
    return isLocalEndpoint(key?.base_url) ? 'local' : 'cloud'
  })

  const filteredProviderModels = computed(() => {
    if (!filterText.value) return providerModels.value
    const q = filterText.value.toLowerCase()
    return providerModels.value.filter((m) => m.id.toLowerCase().includes(q))
  })

  watch(
    () => props.apiKeys,
    () => {
      if (modelForm.value.key) {
        const stillExists = props.apiKeys.some(
          (k) => k.id === modelForm.value.key || k.name === modelForm.value.key,
        )
        if (!stillExists) modelForm.value.key = props.apiKeys[0]?.name ?? ''
      }
    },
    { deep: true },
  )

  watch(() => modelForm.value.id, (id) => {
    if (!id || !isAddingNew.value) return
    const derived = uniqueModelName(deriveModelName(id), props.provider, state.value?.models ?? [])
    if (!modelForm.value.name || modelForm.value.name === lastDerivedName.value) {
      modelForm.value.name = derived
      lastDerivedName.value = derived
    }
  })

  // The single trigger for loading the model list: it fires when the add form
  // opens (null -> key) and whenever the chosen key changes while adding, once
  // per flush, so startAdd/scanAndAdd never double-fetch or fetch a stale key.
  watch(
    () => (isAddingNew.value ? modelForm.value.key : null),
    (keyName) => {
      if (keyName !== null && props.provider !== 'local') {
        loadModels(keyName)
      }
    },
  )

  let loadModelsReqId = 0

  async function loadModels(apiKeyName?: string) {
    if (props.provider === 'local') return
    const mine = ++loadModelsReqId
    providerModels.value = []
    listError.value = ''
    filterText.value = ''
    // A cloud provider is only queried with a chosen credential: an empty key
    // would build the provider with no API key name and list another account's models.
    const keyName = apiKeyName || modelForm.value.key
    if (!keyName) {
      isLoadingModels.value = false
      return
    }
    isLoadingModels.value = true
    try {
      const list = await fetchProviderModels(props.provider, keyName)
      if (mine !== loadModelsReqId) return
      providerModels.value = list
    } catch (e) {
      if (mine === loadModelsReqId) listError.value = errorMessage(e)
    } finally {
      if (mine === loadModelsReqId) isLoadingModels.value = false
    }
  }

  // The file picked from "Discovered on disk": its name and its full path. The path is sent only while the file name is still
  // the picked one, so a name typed by hand is looked up in the model folder as before.
  const discovered = ref<{ filename: string; path: string } | null>(null)

  // The path shown under the file name when adding: the picked file's, while the name is still the picked one. A name typed by hand has no
  // path until the server looks it up in the model directory when the model is saved.
  const discoveredPath = computed(() => (discovered.value?.filename === modelForm.value.filename ? discovered.value.path : ''))

  function startAdd() {
    discovered.value = null
    const defaults = getDefaultModelSettings(props.provider, agentDefaults.value)
    modelForm.value = createEmptyModelForm(props.provider, props.models, agentDefaults.value)
    editingModel.value = {
      name: '',
      provider: props.provider,
      filename: '',
      model_id: '',
      args: [],
      prefill: defaults.prefill,
      provider_config: { api_key_name: '' },
    }
    lastDerivedName.value = ''
    filterText.value = ''
    // Preselect the first configured key; the key watcher then loads its models.
    if (props.provider !== 'local') {
      modelForm.value.key = props.apiKeys[0]?.name ?? ''
    }
    isAddingNew.value = true
  }

  function scanAndAdd(keyName: string) {
    startAdd()
    modelForm.value.key = keyName
  }

  function cancelEdit() {
    discovered.value = null
    editingModel.value = null
    isAddingNew.value = false
  }

  // A cleared number input yields "" under v-model.number (and NaN is possible
  // from odd input), which the backend's numeric fields reject with a 400. On a
  // local provider 0 means "unset" (the runtime derives / defaults), so every
  // non-positive or non-numeric value is saved as 0. On a cloud provider a blank
  // saves as that provider's tier value (agentDefaults) so the provider's own
  // defaults apply; temperature stays 0 (= omitted from the request).
  function normaliseTuningNumber(value: unknown, fallback: unknown): number {
    if (typeof value === 'number' && Number.isFinite(value) && value > 0) return value
    return typeof fallback === 'number' && Number.isFinite(fallback) && fallback > 0 ? fallback : 0
  }

  function normaliseTuning<T extends object>(source: T): T {
    const out = { ...source } as Record<string, unknown>
    const tier = agentDefaults.value as unknown as Record<string, unknown>
    for (const field of NUMERIC_TUNING_FIELDS) {
      const usesTier = props.provider !== 'local' && field !== 'temperature'
      out[field] = normaliseTuningNumber(out[field], usesTier ? tier[field] : 0)
    }
    return out as T
  }

  /** Runs one save: the editor closes when it worked, and otherwise stays as it was and says why. */
  async function save(send: () => Promise<void>) {
    if (isSaving.value) return
    isSaving.value = true
    saveError.value = ''
    try {
      await send()
      cancelEdit()
      emit('refresh')
    } catch (e) {
      saveError.value = errorMessage(e)
    } finally {
      isSaving.value = false
    }
  }

  // An empty list asks for the engine's default arguments.
  const ownArgs = (m: { args?: string[]; default_args?: boolean }) => (m.default_args ? [] : (m.args ?? []))

  async function saveNewModel() {
    const { name, key, id, filename, port, args, default_args, reasoning_enabled, ...rest } = modelForm.value
    const tuning = normaliseTuning(rest)
    const finalName = name || uniqueModelName(deriveModelName(id, filename), props.provider, state.value?.models ?? [])
    if (props.provider === 'local') {
      if (!filename) return
      const picked = discovered.value?.filename === filename ? discovered.value.path : ''
      await save(() => addModel({
        name: finalName,
        provider: 'local',
        filename,
        ...(picked ? { path: picked } : {}),
        port,
        args: ownArgs({ args, default_args }),
        ...tuning,
      }))
    } else {
      if (!id || !modelForm.value.key) return
      const selected = providerModels.value.find(m => m.id === id)
      // A loopback-credential (provisionally local) add never carries
      // reasoning_enabled — the field is meaningless for a local workload and
      // the backend local path ignores it anyway.
      const reasoning = addFormWorkload.value === 'cloud' ? { reasoning_enabled } : {}
      await save(() => addModel({
        name: finalName,
        provider: props.provider,
        model_id: id,
        provider_config: { api_key_name: key },
        ...tuning,
        ...reasoning,
        ...(selected?.pricing ? { pricing: selected.pricing } : {}),
        ...(selected?.limits ? { limits: selected.limits } : {}),
        ...(selected?.meta ? { meta: selected.meta } : {}),
      }))
    }
  }

  const alreadyConfiguredFilenames = computed(() => {
    if (props.provider !== 'local') return new Set<string>()
    return new Set(
      props.models
        .filter((m) => m.provider === 'local')
        .map((m) => m.filename)
        .filter(Boolean) as string[],
    )
  })

  onMounted(() => {
    if (props.provider === 'local') {
      emit('refresh')
    }
  })

  function addDiscoveredModel(m: AvailableModel) {
    if (alreadyConfiguredFilenames.value.has(m.filename)) return
    isAddingNew.value = true
    // Two sizes of one model carry the same name inside, so the second gets a name of its own.
    const name = uniqueModelName(m.metadata?.name || m.name, 'local', props.models)
    modelForm.value = createEmptyModelForm('local', props.models, agentDefaults.value)
    modelForm.value.name = name
    modelForm.value.filename = m.filename
    discovered.value = m.resolved_path ? { filename: m.filename, path: m.resolved_path } : null
    editingModel.value = {
      name,
      provider: 'local',
      filename: m.filename,
      args: [],
      prefill: modelForm.value.prefill,
      provider_config: { api_key_name: '' },
    }
  }

  function handleEdit(model: Model) {
    // Keep the persisted value verbatim (including unset/undefined) so the
    // nullable reasoning_enabled contract survives an edit-save cycle: a model
    // with no explicit override stays unset instead of being coerced to the
    // provider default. The checkbox renders unchecked for unset, checked for
    // an explicit true, and saving an untouched unset value omits the field.
    editingModel.value = JSON.parse(JSON.stringify(model))
    isAddingNew.value = false
  }

  async function saveEdit() {
    const model = editingModel.value
    if (!model?.name) return
    const payload = normaliseTuning(model)
    if (props.provider === 'local') payload.args = ownArgs(model)
    await save(() => updateModel(payload))
  }

  async function handleRemove(name: string) {
    const confirmed = await confirm({
      title: 'Remove Model',
      message: `Remove model "${name}"?`,
      type: 'error',
      confirmText: 'Remove',
      cancelText: 'Cancel',
    })
    if (!confirmed) return
    await removeModel(name)
    emit('refresh')
  }

  const isSubmitDisabled = computed(() => {
    if (isSaving.value) return true
    if (isAddingNew.value) {
      if (props.provider === 'local') {
        return !modelForm.value.filename
      }
      return !modelForm.value.id || !modelForm.value.key
    }
    return !editingModel.value?.name
  })

  return {
    state,
    addModel,
    updateModel,
    removeModel,
    removeAllModels,
    fetchProviderModels,
    providerModels,
    isLoadingModels,
    editingModel,
    isAddingNew,
    modelForm,
    addFormWorkload,
    filterText,
    lastDerivedName,
    agentDefaults,
    loopStrategyOptions,
    filteredProviderModels,
    alreadyConfiguredFilenames,
    listError,
    saveError,
    isSaving,
    engineArgs,
    discoveredPath,
    isSubmitDisabled,
    loadModels,
    startAdd,
    scanAndAdd,
    cancelEdit,
    saveNewModel,
    addDiscoveredModel,
    handleEdit,
    saveEdit,
    handleRemove,
  }
}
