import { onScopeDispose, ref } from 'vue'
import { ModelHubService } from '../../services/modelHubService'
import { asSentence } from '../../domain/modelHub'
import { errorMessage } from '../../utils/errors'
import type { HubModel, HubModelDetails, ModelHubOverview, ModelHubSearch, ModelHubSort } from '../../types/modelHub'

const PAGE = 24
const MOST = 96

/** Searching the models on Hugging Face and opening one. An answer that comes back after a newer question is dropped. */
export function useModelHub() {
  const overview = ref<ModelHubOverview | null>(null)
  const results = ref<HubModel[]>([])
  const searching = ref(false)
  const searched = ref(false)
  const searchError = ref('')
  const canShowMore = ref(false)
  const details = ref<HubModelDetails | null>(null)
  const detailsError = ref('')
  let searchTurn = 0
  let detailsTurn = 0
  let asked: ModelHubSearch = { q: '', sort: 'downloads', limit: PAGE, open: false }

  async function ask() {
    const turn = ++searchTurn
    searching.value = true
    searchError.value = ''
    try {
      const found = await ModelHubService.search({ ...asked })
      if (turn !== searchTurn) return
      results.value = found
      canShowMore.value = found.length >= asked.limit && asked.limit < MOST
      searched.value = true
    } catch (e) {
      if (turn === searchTurn) searchError.value = asSentence(errorMessage(e))
    } finally {
      if (turn === searchTurn) searching.value = false
    }
  }

  /** open leaves out the models that ask for an account and accepted terms. */
  function search(q: string, sort: ModelHubSort, open = false) {
    asked = { q, sort, limit: PAGE, open }
    return ask()
  }

  function showMore() {
    asked.limit = Math.min(asked.limit + PAGE, MOST)
    return ask()
  }

  async function open(id: string) {
    const turn = ++detailsTurn
    details.value = null
    detailsError.value = ''
    try {
      const found = await ModelHubService.model(id)
      if (turn === detailsTurn) details.value = found
    } catch (e) {
      if (turn === detailsTurn) detailsError.value = asSentence(errorMessage(e))
    }
  }

  function close() {
    detailsTurn++
    details.value = null
    detailsError.value = ''
  }

  // The folder and the memory only add hints, so a failure to read them does not stand in the way of a search.
  async function loadOverview() {
    overview.value = await ModelHubService.overview().catch(() => null)
  }

  onScopeDispose(() => {
    searchTurn++
    detailsTurn++
  })

  return { overview, results, searching, searched, searchError, canShowMore, details, detailsError, search, retry: ask, showMore, open, close, loadOverview }
}
