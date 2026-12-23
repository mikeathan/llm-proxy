import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { BOARD_DRAFT_KIND, useBoardDrafts } from '../../../composables/assistant/useBoardDrafts'
import { memoryStorage } from '../../helpers/memoryStorage'
import type { ToolCardPayload } from '../../../types/panels'

const panel = (id: string) => ({ id, title: id.toUpperCase(), pieces: [{ kind: 'number', title: 'N', tool: 'source__x' }] })
const board = (title = 'Home network', ids: string[][] = [['a', 'b'], ['c']]) => ({ title, sections: ids.map((row, i) => ({ title: i ? '' : 'Today', panels: row.map(panel) })) })
const card = (d: unknown, kind = BOARD_DRAFT_KIND): ToolCardPayload => ({ kind, data: d, workspace_id: 'ws' })

describe('useBoardDrafts', () => {
  it('shows one card per board in the conversation on screen, and a redraft replaces the open one', () => {
    const { offer, visible, cards } = useBoardDrafts(ref('a'), memoryStorage())
    offer('a', card(board()))
    offer('a', card(board('Home network', [['a']])))
    offer('b', card(board()))
    expect(cards.value).toHaveLength(2)
    expect(visible.value.map((c) => c.board.sections.length)).toEqual([1])
  })

  it('ignores a replayed event', () => {
    const { offer, cards } = useBoardDrafts(ref('a'), memoryStorage())
    offer('a', card(board()))
    offer('a', card(board()))
    expect(cards.value).toHaveLength(1)
  })

  it('draws only the kind it knows and only data of the checked shape', () => {
    const { offer, cards } = useBoardDrafts(ref('a'), memoryStorage())
    offer('a', card(board(), 'panel_draft'))
    for (const bad of [
      '<b>not a board</b>', null, { title: 5, sections: [] }, { title: 'x', sections: [] }, { title: 'x', sections: [{ panels: [] }] },
      { title: 'x', sections: [{ panels: [{ id: 'a' }] }] }, { title: 'x', sections: [{ title: 7, panels: [panel('a')] }] }, { sections: [{ panels: [panel('a')] }] },
    ]) offer('a', card(bad))
    expect(cards.value).toHaveLength(0)
  })

  it('an added card is frozen; Not now stays said for that draft', () => {
    const { offer, cards, markAdded, dismiss } = useBoardDrafts(ref('a'), memoryStorage())
    offer('a', card(board()))
    markAdded(cards.value[0]!.key)
    offer('a', card(board('Home network', [['z']])))
    expect(cards.value).toHaveLength(2)
    expect(cards.value[0]!.added).toBe(true)
    dismiss(cards.value[1]!.key)
    offer('a', card(board('Home network', [['z']])))
    expect(cards.value).toHaveLength(1)
  })

  it('keeps the cards across a reload', async () => {
    const storage = memoryStorage()
    useBoardDrafts(ref('a'), storage).offer('a', card(board()))
    await nextTick()
    expect(useBoardDrafts(ref('a'), storage).cards.value).toHaveLength(1)
  })

  it('keeps the note beside the board, never in it, and a redraft without one clears it', async () => {
    const storage = memoryStorage()
    const { offer, cards } = useBoardDrafts(ref('a'), storage)
    offer('a', card({ ...board(), note: 'A: made from the answer.' }))
    expect(cards.value[0]!.note).toBe('A: made from the answer.')
    expect(cards.value[0]!.board).not.toHaveProperty('note')
    await nextTick()
    expect(useBoardDrafts(ref('a'), storage).cards.value[0]!.note).toBe('A: made from the answer.')
    offer('a', card(board('Home network', [['z']])))
    expect(cards.value).toHaveLength(1)
    expect(cards.value[0]!.note).toBeUndefined()
  })
})
