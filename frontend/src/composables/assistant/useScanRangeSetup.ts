import { computed, ref, type Ref } from 'vue'
import { NetauditService } from '../../services/netaudit/netauditService'
import { isPassphraseRefused } from '../../services/httpClient'
import { errorMessage, PASSPHRASE_NOT_ENTERED } from '../../utils/errors'
import type { ScopePreview, SetupState } from '../../types/setup'

// The per-scan cap on addresses (backend scanscope.DefaultMaxHosts): a bigger block can be added but no single scan can use all of it.
const MAX_HOSTS_PER_SCAN = 1024
const PREVIEW_ERROR = 'What adding this range would do could not be loaded.'
const ADD_ERROR = 'The range was not added.'

/**
 * One "add this scan range" card. It asks the server what adding the block would do (a preview that changes nothing), and decides its
 * state from the answer: refused (it can never be added), offered, or already added (a replayed card). Adding saves the ranges read
 * again just now plus the block, so a range edited in another tab is kept; the server asks for the passphrase because it widens (the
 * app's one confirm dialog), and a cancelled dialog leaves the card offered.
 */
export function useScanRangeSetup(target: Readonly<Ref<string>>) {
  const state = ref<SetupState>('loading')
  const preview = ref<ScopePreview | null>(null)
  const message = ref('')
  const busy = ref(false)

  const hosts = computed(() => preview.value?.added[0]?.hosts ?? 0)
  const tooBigForOneScan = computed(() => hosts.value > MAX_HOSTS_PER_SCAN)

  async function load(): Promise<void> {
    if (!target.value) {
      state.value = 'scanning-off'
      return
    }
    try {
      preview.value = await NetauditService.previewScope(target.value)
      state.value = preview.value.refused ? 'refused' : preview.value.widens ? 'offered' : 'added'
    } catch (err) {
      message.value = errorMessage(err, PREVIEW_ERROR)
      state.value = 'error'
    }
  }

  async function add(): Promise<void> {
    busy.value = true
    message.value = ''
    try {
      const now = await NetauditService.scope()
      await NetauditService.updateScope({ entries: [...now.ranges.map((r) => r.cidr), target.value] })
      state.value = 'added'
    } catch (err) {
      message.value = isPassphraseRefused(err) ? PASSPHRASE_NOT_ENTERED : errorMessage(err, ADD_ERROR)
    } finally {
      busy.value = false
    }
  }

  return { state, preview, message, busy, hosts, tooBigForOneScan, load, add }
}
