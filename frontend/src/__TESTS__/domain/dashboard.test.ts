import { describe, expect, it } from 'vitest'
import { addBoard, addCard, arrangementOf, resetToShipped, setSpacing, boardHasDetail, boardsToOffer, cardsToOffer, stackSourcesOf, sourceIsOn, isOnBoard, pinToHome, reconcile, removeBoard, removeCard, renameBoard, shippedLayout, sizeForWidth, visibleLayout, newShippedCards, boardTabs, viewOf, removeCardEverywhere, editBoard, settleLayout, addDraftedBoard } from '../../domain/dashboard'
import { arrangeBoard, sizeCard } from '../../domain/dashboardGrid'
import { ARRANGEMENTS, BOARD_TEMPLATES, HOME_BOARD_ID, MAX_BOARDS, MAX_CARDS_PER_BOARD } from '../../constants/dashboard'
import { CARD_DEFS } from '../../components/dashboard/cardRegistry'
import type { DashboardBoard, DashboardCardDef, DashboardLayout } from '../../types/dashboard'

const everyCard = new Set(BOARD_TEMPLATES.flatMap((t) => t.cards.map((c) => c.id)))
const small: DashboardLayout = {
  boards: [
    { id: 'home', name: 'Home', cards: [{ id: 'a', cols: 4, rows: 1 }, { id: 'b', cols: 8, rows: 2 }, { id: 'c', cols: 3, rows: 1 }] },
    { id: 'network', name: 'Network', cards: [{ id: 'a', cols: 12, rows: 1 }] },
  ],
}
const arrangeLayout = (l: DashboardLayout, board: string, rows: readonly (readonly number[])[]) => editBoard(l, board, (b) => arrangeBoard(b, rows))
const resizeCard = (l: DashboardLayout, board: string, id: string, size: { cols?: number; h?: number }) => editBoard(l, board, (b) => sizeCard(b, id, size))
const ids = (l: DashboardLayout, board: string) => l.boards.find((b) => b.id === board)?.cards.map((c) => c.id)

describe('shippedLayout and reconcile', () => {
  it('starts with Home and every stack board, not the boards that carry no stack', () => {
    const ids = shippedLayout().boards.map((b) => b.id)
    expect(ids[0]).toBe(HOME_BOARD_ID)
    expect(ids).toEqual(BOARD_TEMPLATES.map((t) => t.id))
  })

  it('shows the shipped boards while nothing is stored', () => {
    expect(reconcile({ boards: [] }, everyCard)).toEqual(shippedLayout())
  })

  it('drops a card the screen has no definition for and keeps the rest in order', () => {
    const out = reconcile(small, new Set(['a', 'c']))
    expect(ids(out, 'home')).toEqual(['a', 'c'])
  })

  it('puts Home back when a stored layout has lost it', () => {
    const out = reconcile({ boards: [small.boards[1]!] }, everyCard)
    expect(out.boards[0]!.id).toBe(HOME_BOARD_ID)
    expect(out.boards).toHaveLength(2)
  })

  it('does not share card objects with the shipped templates', () => {
    const a = shippedLayout()
    a.boards[0]!.cards[0]!.cols = 3
    expect(shippedLayout().boards[0]!.cards[0]!.cols).not.toBe(3)
  })
})

describe('editing a board', () => {
  it('resizes one card on one board only', () => {
    const out = resizeCard(small, 'home', 'a', { cols: 12, h: 3 })
    expect(out.boards[0]!.cards[0]).toMatchObject({ id: 'a', cols: 12, h: 3 })
    expect(out.boards[1]!.cards[0]!.cols).toBe(12)
    expect(small.boards[0]!.cards[0]!.cols).toBe(4)
  })

  it('removes a card', () => {
    expect(ids(removeCard(small, 'home', 'b'), 'home')).toEqual(['a', 'c'])
  })

  it('adds a card at the end once, and never past the limit', () => {
    const added = addCard(small, 'network', { id: 'z', cols: 4, rows: 1 })
    expect(ids(added, 'network')).toEqual(['a', 'z'])
    expect(ids(addCard(added, 'network', { id: 'z', cols: 4, rows: 1 }), 'network')).toEqual(['a', 'z'])
    const full: DashboardLayout = { boards: [{ id: 'home', name: 'Home', cards: Array.from({ length: MAX_CARDS_PER_BOARD }, (_, i) => ({ id: `c${i}`, cols: 4, rows: 1 })) }] }
    expect(addCard(full, 'home', { id: 'extra', cols: 4, rows: 1 }).boards[0]!.cards).toHaveLength(MAX_CARDS_PER_BOARD)
  })
})

describe('pinning to Home', () => {
  it('copies a card to Home at a small size', () => {
    const out = pinToHome({ boards: [{ id: 'home', name: 'Home', cards: [] }, small.boards[1]!] }, 'a')
    expect(out.boards[0]!.cards).toEqual([{ id: 'a', cols: 4, rows: 1 }])
    expect(isOnBoard(out, 'home', 'a')).toBe(true)
    expect(isOnBoard(out, 'network', 'a')).toBe(true)
  })

  it('does not pin a card Home already has', () => {
    expect(pinToHome(small, 'a').boards[0]!.cards).toHaveLength(3)
  })
})

describe('board arrangements', () => {
  it.each([['four', [3, 3, 3, 3]], ['two', [6, 6]], ['one', [12]], ['narrow-wide', [4, 8]]] as const)('%s puts the cards in these columns and keeps each its height and order', (id, widths) => {
    const tall = resizeCard(small, 'home', 'b', { h: 3 })
    const out = arrangeLayout(tall, 'home', [widths])
    const home = out.boards[0]!
    expect(home.cards.slice(0, widths.length).map((c) => c.cols)).toEqual(widths.slice(0, 3))
    expect(home.cards.map((c) => [c.id, c.h])).toEqual([['a', undefined], ['b', 3], ['c', undefined]])
    expect(arrangementOf(home)).toBe(id)
    expect(out.boards[1]).toEqual(small.boards[1])
  })

  it('recognises every arrangement it offers once applied, rows of different columns included', () => {
    const many: DashboardLayout = { boards: [{ id: 'home', name: 'Home', cards: ['a', 'b', 'c', 'd', 'e', 'f'].map((id) => ({ id, cols: 6 as const, rows: 1 as const })) }] }
    for (const a of ARRANGEMENTS) expect(arrangementOf(arrangeLayout(many, 'home', a.rows).boards[0]!)).toBe(a.id)
  })

  it('offers only arrangements that can be drawn, each row adding to twelve', () => {
    expect(ARRANGEMENTS.every((a) => a.rows.length >= 1 && a.rows.every((r) => r.reduce((x, y) => x + y, 0) === 12 && r.every((w) => w >= 3)))).toBe(true)
  })

  it('reads a board as shipped until it is edited, and as custom when a card differs', () => {
    expect(arrangementOf(shippedLayout().boards[0]!)).toBe('shipped')
    expect(arrangementOf(small.boards[0]!)).toBe('custom')
    const two = arrangeLayout(small, 'home', [[6, 6]])
    const mixed = resizeCard(two, 'home', 'a', { cols: 5 })
    expect(arrangementOf(mixed.boards[0]!)).toBe('custom')
  })

  it('goes back to the shipped arrangement of a shipped board', () => {
    const edited = removeCard(shippedLayout(), 'radio', 'radio-findings')
    expect(resetToShipped(arrangeLayout(edited, 'radio', [[6, 6]]), 'radio')).toEqual(shippedLayout())
  })

  it('leaves a board that did not ship as it is', () => {
    const custom: DashboardLayout = { boards: [{ id: 'mine', name: 'Mine', cards: [{ id: 'a', cols: 3, rows: 1 }] }] }
    expect(resetToShipped(custom, 'mine')).toEqual(custom)
  })

  it('keeps the spacing of one board, normal spacing stored as nothing', () => {
    const tight = setSpacing(small, 'home', 'tight')
    expect(tight.boards[0]!.spacing).toBe('tight')
    expect(tight.boards[1]).toBe(small.boards[1])
    expect('spacing' in setSpacing(tight, 'home', 'normal').boards[0]!).toBe(false)
    expect(setSpacing(small, 'home', 'normal')).toBe(small)
  })
})
describe('boards', () => {
  it('adds a blank board with a fresh id each time', () => {
    const one = addBoard({ boards: [] })
    const two = addBoard(one.layout)
    expect(one.id).toBe('new-board')
    expect(two.id).toBe('new-board-2')
    expect(two.layout.boards.map((b) => b.name)).toEqual(['New board', 'New board'])
  })

  it('adds a shipped board with its cards', () => {
    const t = BOARD_TEMPLATES.find((b) => b.id === 'radio')!
    const out = addBoard({ boards: [] }, t)
    expect(out.layout.boards[0]!.cards.map((c) => c.id)).toEqual(t.cards.map((c) => c.id))
  })

  it('stops at the limit', () => {
    const full: DashboardLayout = { boards: Array.from({ length: MAX_BOARDS }, (_, i) => ({ id: `b${i}`, name: 'B', cards: [] })) }
    expect(addBoard(full)).toEqual({ layout: full, id: null })
  })

  it('never removes Home', () => {
    expect(removeBoard(small, HOME_BOARD_ID)).toBe(small)
    expect(removeBoard(small, 'network').boards.map((b) => b.id)).toEqual(['home'])
  })

  it('renames a board, trimmed, and refuses an empty or over-long name', () => {
    expect(renameBoard(small, 'network', '  Wi-Fi  ').boards[1]!.name).toBe('Wi-Fi')
    expect(renameBoard(small, 'network', '   ')).toBe(small)
    expect(renameBoard(small, 'network', 'x'.repeat(41))).toBe(small)
  })

  it('offers the stack boards that are not on the dashboard', () => {
    const without = removeBoard(shippedLayout(), 'radio')
    expect(boardsToOffer(without).map((t) => t.id)).toEqual(['radio'])
    expect(boardsToOffer(shippedLayout())).toEqual([])
  })
})

describe('sizeForWidth', () => {
  it.each([[100, 'xs'], [299, 'xs'], [300, 'sm'], [326, 'sm'], [559, 'sm'], [560, 'lg'], [1100, 'lg']] as const)('a card %ipx wide is %s', (px, size) => {
    expect(sizeForWidth(px)).toBe(size)
  })

  it.each([0, -5, Number.NaN, Number.POSITIVE_INFINITY])('counts %s, which is not a measured width, as large so nothing is hidden before layout', (px) => {
    expect(sizeForWidth(px)).toBe('lg')
  })

  describe('stacks that are off', () => {
    const def = (id: string, source: string) => ({ id, source }) as unknown as DashboardCardDef
    const defs = [def('h', 'host'), def('n', 'network'), def('r', 'radio'), def('a', 'automations')]

    it('offers every card while the list of stacks is not known', () => {
      expect(cardsToOffer(defs, null).map((d) => d.id)).toEqual(['h', 'n', 'r', 'a'])
    })

    it('offers a stack card only while the stack has a module on, and every other card always', () => {
      expect(cardsToOffer(defs, new Set(['network'])).map((d) => d.id)).toEqual(['h', 'n', 'a'])
      expect(cardsToOffer(defs, new Set()).map((d) => d.id)).toEqual(['h', 'a'])
      expect(sourceIsOn(null, new Set())).toBe(true)
    })

    it('offers a stack board only while the stack is on', () => {
      const without: DashboardLayout = { boards: shippedLayout().boards.filter((b) => b.id !== 'radio' && !b.id.startsWith('network')) }
      expect(boardsToOffer(without, new Set(['radio'])).map((t) => t.id)).toEqual(['radio'])
      expect(boardsToOffer(without, new Set()).map((t) => t.id)).toEqual([])
      expect(boardsToOffer(without, null).map((t) => t.id)).toEqual(['network', 'radio'])
    })
  })
})

describe('visibleLayout and newShippedCards', () => {
  const def = (id: string, source: DashboardCardDef['source']) => [id, { id, source } as DashboardCardDef] as const
  const defs = new Map([def('a', 'host'), def('n', 'network'), def('r', 'radio'), def('network-posture', 'network'), def('network-overview', 'network')])
  const layout: DashboardLayout = {
    boards: [
      { id: 'home', name: 'Home', cards: [{ id: 'a', cols: 4, rows: 1 }, { id: 'n', cols: 4, rows: 1 }, { id: 'r', cols: 4, rows: 1 }] },
      { id: 'network', name: 'Network', cards: [{ id: 'n', cols: 12, rows: 1 }] },
      { id: 'mine', name: 'Mine', cards: [{ id: 'r', cols: 6, rows: 1 }, { id: 'a', cols: 6, rows: 1 }] },
    ],
  }

  it('shows everything while the stacks are not known', () => {
    expect(visibleLayout(layout, defs, null)).toBe(layout)
  })

  it('hides the board and the cards of a stack that is off, and keeps the owner\'s other cards', () => {
    const shown = visibleLayout(layout, defs, new Set(['network']))
    expect(shown.boards.map((b) => b.id)).toEqual(['home', 'network', 'mine'])
    expect(ids(shown, 'home')).toEqual(['a', 'n'])
    expect(ids(shown, 'mine')).toEqual(['a'])
    expect(visibleLayout(layout, defs, new Set()).boards.map((b) => b.id)).toEqual(['home', 'mine']) // no Network board
    expect(layout.boards[0]!.cards).toHaveLength(3) // the saved layout is not changed
  })

  it('lists the cards a shipped board now has and the saved copy lacks, except those already offered', () => {
    const saved: DashboardBoard = { id: 'network', name: 'Network', cards: [{ id: 'network-posture', cols: 8, rows: 1 }] }
    expect(newShippedCards(saved, [], null, defs)).toEqual(['network-overview'])
    expect(newShippedCards(saved, ['network-overview'], null, defs)).toEqual([])
    expect(newShippedCards(saved, [], new Set(), defs)).toEqual([]) // the stack is off
    expect(newShippedCards({ id: 'mine', name: 'Mine', cards: [] } as DashboardBoard, [], null, defs)).toEqual([]) // a board that did not ship has no shipped cards
  })
})

describe('the Today card reaches a Home saved before it existed', () => {
  const defs = new Map([['assistant-recent', { id: 'assistant-recent', source: 'assistant' } as DashboardCardDef], ['newsroom-today', { id: 'newsroom-today', source: 'newsroom' } as DashboardCardDef]])
  const saved: DashboardBoard = { id: 'home', name: 'Home', cards: [{ id: 'assistant-recent', cols: 6, rows: 1 }] }

  it('is offered through the "New on this board" notice while the Newsroom is on, and not while it is off', () => {
    expect(newShippedCards(saved, [], new Set(['newsroom']), defs)).toEqual(['newsroom-today'])
    expect(newShippedCards(saved, [], new Set(['network']), defs)).toEqual([])
    expect(newShippedCards(saved, ['newsroom-today'], new Set(['newsroom']), defs)).toEqual([])
  })
})

describe("boardTabs: a stack's boards are one tab with sub-tabs", () => {
  const shipped = shippedLayout()
  const on = new Set(['network', 'radio', 'newsroom'])

  it('shows Network once, with every Network board as a sub-tab, in the shipped order', () => {
    const tabs = boardTabs(shipped.boards, on)
    expect(tabs.map((t) => t.label)).toEqual(['Home', 'LLM and host', 'Network', 'Radio', 'Newsroom', 'Around me', 'Lab', 'Agents', 'Automations'])
    const network = tabs.find((t) => t.group === 'network')!
    expect(network.subTabs.map((s) => s.label)).toEqual(['Overview', 'Devices', 'Traffic', 'Findings', 'Activity'])
    expect(network.id).toBe('network')
    expect(network.subTabs.every((s) => s.present)).toBe(true)
  })

  it('lists a sub-tab the saved layout lacks, marked absent, so opening it can add it', () => {
    const saved = { boards: shipped.boards.filter((b) => b.id !== 'network-traffic') }
    const network = boardTabs(saved.boards, on).find((t) => t.group === 'network')!
    expect(network.subTabs.find((s) => s.id === 'network-traffic')).toMatchObject({ label: 'Traffic', present: false })
  })

  it('opens the first board of the group the layout has when the group tab is chosen', () => {
    const saved = { boards: shipped.boards.filter((b) => b.id !== 'network') }
    expect(boardTabs(saved.boards, on).find((t) => t.group === 'network')!.id).toBe('network-devices')
  })

  it('has no Network tab when no Network board is on the layout or the stack is off', () => {
    expect(boardTabs(shipped.boards.filter((b) => !b.id.startsWith('network')), on).some((t) => t.group === 'network')).toBe(false)
    expect(boardTabs(shipped.boards, new Set(['radio'])).some((t) => t.group === 'network')).toBe(false)
  })

  it('shows the Newsroom as one tab with Brief and Feed, each a page in place of cards (ADR-0089)', () => {
    const newsroom = boardTabs(shipped.boards, on).find((t) => t.group === 'newsroom')!
    expect(newsroom).toMatchObject({ id: 'newsroom', label: 'Newsroom' })
    expect(newsroom.subTabs.map((s) => [s.id, s.label])).toEqual([['newsroom', 'Brief'], ['newsroom-feed', 'Feed']])
    expect([viewOf('newsroom'), viewOf('newsroom-feed'), viewOf('network')]).toEqual(['newsroom-brief', 'newsroom-feed', undefined])
    expect(boardTabs(shipped.boards, new Set(['network'])).some((t) => t.group === 'newsroom'), 'no tab while the stack is off').toBe(false)
  })

  it('keeps a saved Newsroom board of cards as the Brief: the saved cards are not drawn, and the Feed is offered as a sub-tab to add', () => {
    const saved = { boards: [...shipped.boards.filter((b) => !b.id.startsWith('newsroom')), { id: 'newsroom', name: 'Newsroom', cards: [{ id: 'newsroom-brief', cols: 12 as const, rows: 1 as const }] }] }
    const newsroom = boardTabs(saved.boards, on).find((t) => t.group === 'newsroom')!
    expect(newsroom.subTabs).toEqual([{ id: 'newsroom', label: 'Brief', present: true }, { id: 'newsroom-feed', label: 'Feed', present: false }])
  })

  it("leaves a board of the owner's own as one tab with its own name", () => {
    const own = { id: 'mine', name: 'My board', cards: [] }
    expect((() => { const t = boardTabs([...shipped.boards, own], on); return t[t.length - 1] })()).toMatchObject({ id: 'mine', label: 'My board', subTabs: [] })
  })
})

describe('boards offered when a group is on the layout', () => {
  it('offers a group once, as its first board, and not at all when any of it is on the layout', () => {
    const without = { boards: shippedLayout().boards.filter((b) => !b.id.startsWith('network')) }
    expect(boardsToOffer(without).filter((t) => t.group === 'network').map((t) => t.id)).toEqual(['network'])
    expect(boardsToOffer({ boards: shippedLayout().boards.filter((b) => b.id !== 'network-traffic') }).some((t) => t.group === 'network')).toBe(false)
  })
})

describe('what a board shares: Simple or Advanced only where something changes with it', () => {
  const defs = new Map(CARD_DEFS.map((d) => [d.id, d]))
  const board = (id: string, cards: string[]): DashboardBoard => ({ id, name: id, cards: cards.map((c) => ({ id: c, cols: 12, rows: 1 })) })

  it('marks exactly the cards whose content changes with the mode', () => {
    expect(CARD_DEFS.filter((d) => d.detail).map((d) => d.id).sort()).toEqual([
      'network-audits', 'network-devices', 'network-findings', 'network-timeline', 'network-traffic', 'radio-around', 'radio-devices', 'radio-findings', 'radio-networks',
    ])
  })

  it('offers the switch on a board with such a card and not on one without', () => {
    expect(boardHasDetail(board('network-devices', ['network-devices']), defs)).toBe(true)
    expect(boardHasDetail(board('network', ['network-overview']), defs)).toBe(false)
    expect(boardHasDetail(board('host', ['host-health']), defs)).toBe(false)
  })

  it('shares nothing on the Newsroom boards, even when a layout saved long ago lists network cards on them', () => {
    const stale = board('newsroom', ['newsroom-brief', 'network-findings'])
    expect(stackSourcesOf(stale, defs)).toEqual({ network: false, radio: false })
    expect(boardHasDetail(stale, defs)).toBe(false)
    expect(stackSourcesOf(board('network-devices', ['network-devices']), defs)).toEqual({ network: true, radio: false })
  })

  it('empties a view board of the cards an older layout kept on it, and leaves other boards alone', () => {
    const stored: DashboardLayout = { boards: [board('home', ['newsroom-today']), board('newsroom', ['newsroom-latest', 'network-findings']), board('newsroom-feed', ['network-findings'])] }
    const out = reconcile(stored, new Set(CARD_DEFS.map((d) => d.id)))
    expect(ids(out, 'newsroom')).toEqual([])
    expect(ids(out, 'newsroom-feed')).toEqual([])
    expect(ids(out, 'home')).toEqual(['newsroom-today'])
  })
})

// A panel's card is the owner's own: it is kept even when the screen has not read the panels yet (or could not), so the next edit never saves it away.
it('reconcile keeps panel cards it has no definition for', () => {
  const stored: DashboardLayout = { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'panel-tv', cols: 6, rows: 1 }, { id: 'gone', cols: 4, rows: 1 }] }] }
  const out = reconcile(stored, new Set())
  expect(out.boards.find((b) => b.id === 'home')!.cards.map((c) => c.id)).toEqual(['panel-tv'])
  const edited = resizeCard(out, 'home', 'panel-tv', { cols: 12 })
  expect(edited.boards.find((b) => b.id === 'home')!.cards).toMatchObject([{ id: 'panel-tv', cols: 12, rows: 1 }])
})

describe('removeCardEverywhere', () => {
  it('takes a card off every board and leaves the rest', () => {
    const layout = { boards: [
      { id: 'home', name: 'Home', cards: [{ id: 'panel-tv', cols: 6, rows: 1 }, { id: 'x', cols: 6, rows: 1 }] },
      { id: 'b', name: 'B', cards: [{ id: 'panel-tv', cols: 6, rows: 1 }] },
    ] } as unknown as Parameters<typeof removeCardEverywhere>[0]
    const out = removeCardEverywhere(layout, 'panel-tv')
    expect(out.boards.map((b) => b.cards.map((c) => c.id))).toEqual([['x'], []])
  })
})

describe('board edits that place cards', () => {
  it('returns the very same layout when an edit changes nothing', () => {
    expect(editBoard(small, 'home', (b) => b)).toBe(small)
    expect(editBoard(small, 'nowhere', (b) => ({ ...b, name: 'x' }))).toBe(small)
  })

  it('gives a card added to a board with sections a place, and leaves other boards alone', () => {
    const sectioned = arrangeLayout(small, 'home', [[6, 6]])
    const added = addCard(sectioned, 'home', { id: 'z', cols: 4, rows: 1 })
    const out = settleLayout(added)
    expect(out.boards[0]!.cards.find((c) => c.id === 'z')).toMatchObject({ section: 'main' })
    expect(out.boards[1]).toBe(added.boards[1])
  })

  it('drops the place a card still carries on a board that has no sections (put back after the board went to Default)', () => {
    const stale: DashboardLayout = { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'a', cols: 4, rows: 1, section: 'gone', column: 1 }] }] }
    expect(settleLayout(stale).boards[0]!.cards[0]).toEqual({ id: 'a', cols: 4, rows: 1 })
  })
})

describe('addDraftedBoard', () => {
  const sections = [{ name: 'Today', panelIds: ['a', 'b'] }, { name: '', panelIds: ['c'] }, { name: 'Three', panelIds: ['d', 'e', 'f'] }]

  it('adds a board of sections whose panels are its columns, equal in width', () => {
    const { layout, id } = addDraftedBoard({ boards: [] }, 'Home network', sections)
    const board = layout.boards.find((b) => b.id === id)
    expect(board?.name).toBe('Home network')
    expect(board?.sections?.map((s) => [s.name, s.columns])).toEqual([['Today', [6, 6]], ['', [12]], ['Three', [4, 4, 4]]])
    expect(board?.cards.map((c) => [c.id, c.section, c.column, c.cols, c.rows])).toEqual([
      ['panel-a', board?.sections?.[0].id, 0, 6, 1], ['panel-b', board?.sections?.[0].id, 1, 6, 1],
      ['panel-c', board?.sections?.[1].id, 0, 12, 1],
      ['panel-d', board?.sections?.[2].id, 0, 4, 1], ['panel-e', board?.sections?.[2].id, 1, 4, 1], ['panel-f', board?.sections?.[2].id, 2, 4, 1],
    ])
    expect(new Set(board?.sections?.map((s) => s.id)).size).toBe(3)
  })

  it('keeps the boards that were there and gives a taken name a free id', () => {
    const first = addDraftedBoard({ boards: [] }, 'Home network', sections)
    const second = addDraftedBoard(first.layout, 'Home network', sections)
    expect(second.layout.boards).toHaveLength(2)
    expect(second.id).not.toBe(first.id)
  })

  it('cuts a long name to what the server takes, and refuses at the board limit', () => {
    const long = addDraftedBoard({ boards: [] }, 'x'.repeat(80), sections)
    expect(long.layout.boards[0].name.length).toBeLessThanOrEqual(40)
    const full: DashboardLayout = { boards: Array.from({ length: MAX_BOARDS }, (_, i) => ({ id: `b${i}`, name: `B${i}`, cards: [] })) }
    expect(addDraftedBoard(full, 'More', sections)).toEqual({ layout: full, id: null })
  })
})
