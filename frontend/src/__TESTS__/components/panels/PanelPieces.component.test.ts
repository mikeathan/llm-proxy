import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { DASHBOARD_CARD_SIZE } from '../../../constants/dashboard'
import { mount } from '@vue/test-utils'
import PanelPieces from '../../../components/panels/PanelPieces.vue'
import type { PieceView } from '../../../types/panels'

describe('PanelPieces', () => {
  it('draws each kind as text, and a piece that failed says why while the others still show', () => {
    const pieces: PieceView[] = [
      { kind: 'number', title: 'Power', number: 41.257, unit: 'W' },
      { kind: 'status', title: 'Door', value: '<img src=x onerror=alert(1)>', ok: false },
      { kind: 'text', title: 'Note', problem: 'The source did not answer (HTTP 500).' },
      { kind: 'list', title: 'Top', items: [{ label: 'a', value: '1' }], more: 3 },
      { kind: 'table', title: 'Rooms', columns: ['Room', 'C'], rows: [['Hall', '20']] },
      { kind: 'chart', title: 'Energy', points: [{ x: 'mon', y: 1 }, { x: 'tue', y: 3 }] },
    ]
    const w = mount(PanelPieces, { props: { pieces } })
    expect(w.findAll('[data-test="panel-piece"]')).toHaveLength(6)
    const all = ['number', 'status', 'text', 'list', 'table', 'chart'].map((k) => w.get(`[data-kind="${k}"]`))
    expect(all[0]!.text()).toContain('41.26')
    expect(all[1]!.text()).toContain('<img src=x onerror=alert(1)>')
    expect(w.find('img').exists()).toBe(false)
    expect(w.get('[data-test="piece-problem"]').text()).toBe('The source did not answer (HTTP 500).')
    expect(all[3]!.text()).toContain('and 3 more')
    expect(all[4]!.find('td').text()).toBe('Hall')
    expect(all[5]!.get('[data-test="chart-plot"]').attributes('aria-label')).toBe('Energy: 2 points, from 1 at mon to 3 at tue')
  })

  it('says which rows a total left out, as text, and nothing beside a problem', () => {
    const w = mount(PanelPieces, { props: { pieces: [
      { kind: 'number', title: 'Size', number: 10, unit: 'GB', note: '1 of 5 rows has no number <b>and</b> is left out.' },
      { kind: 'number', title: 'Other', problem: 'no row has a number', note: 'x' },
    ] } })
    expect(w.findAll('[data-test="piece-note"]').map((n) => n.text())).toEqual(['1 of 5 rows has no number <b>and</b> is left out.'])
  })

  it('keeps a long table and a long list inside their own scrolling box, so the card does not grow with the rows', () => {
    const rows = Array.from({ length: 50 }, (_, i) => [`Film ${i}`, '2020'])
    const w = mount(PanelPieces, { props: { pieces: [
      { kind: 'table', title: 'Films', columns: ['Title', 'Year'], rows },
      { kind: 'list', title: 'Top', items: rows.map((r) => ({ label: r[0]! })) },
    ] } })
    const box = w.get('[data-test="panel-table-scroll"]')
    expect(box.classes()).toEqual(expect.arrayContaining(['max-h-80', 'overflow-auto']))
    expect(box.get('th').classes()).toContain('sticky')
    expect(w.get('[data-kind="list"] ul').classes()).toEqual(expect.arrayContaining(['max-h-80', 'overflow-y-auto']))
  })

  it('sorts a table by the heading clicked: by value for a time, ascending then descending then as it came', async () => {
    const pieces: PieceView[] = [{ kind: 'table', title: 'Films', columns: ['Title', 'Length'],
      rows: [['B', '1h 29m'], ['A', '45s'], ['C', '2h']], keys: [[null, 5393], [null, 45], [null, 7200]] }]
    const w = mount(PanelPieces, { props: { pieces } })
    const firstCol = () => w.findAll('tbody tr').map((r) => r.findAll('td')[0]!.text())
    const heads = w.findAll('[data-test="table-sort"]')
    expect(firstCol()).toEqual(['B', 'A', 'C'])
    await heads[1]!.trigger('click')
    expect(firstCol()).toEqual(['A', 'B', 'C'])
    expect(w.findAll('th')[1]!.attributes('aria-sort')).toBe('ascending')
    await heads[1]!.trigger('click')
    expect(firstCol()).toEqual(['C', 'B', 'A'])
    expect(w.findAll('th')[1]!.attributes('aria-sort')).toBe('descending')
    await heads[1]!.trigger('click')
    expect(firstCol()).toEqual(['B', 'A', 'C'])
    expect(w.findAll('th')[0]!.attributes('aria-sort')).toBe('none')
  })

  it('keeps showing the last reading when a refresh found nothing, and says so beside it', () => {
    const pieces: PieceView[] = [{ kind: 'number', title: 'Humidity', number: 86, unit: '%', kept: 'the answer has nothing at "data[0].values[0].value"' }]
    const w = mount(PanelPieces, { props: { pieces } })
    expect(w.text()).toContain('86')
    expect(w.find('[data-test="piece-problem"]').exists()).toBe(false)
    expect(w.get('[data-test="piece-kept"]').text()).toContain('nothing at')
  })

  // A service that did not answer leaves the last good reading with how old it is (ADR-0113); a reading kept for nothing at its path keeps its old words.
  it('says how old a kept reading is, and why it was kept', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-05T09:12:00Z'))
    try {
      const w = mount(PanelPieces, { props: { pieces: [
        { kind: 'number', title: 'Blocked', number: 1234, kept: 'the source could not be reached', kept_at: '2026-12-05T09:00:00Z' },
        { kind: 'number', title: 'Power', number: 9, kept: 'the answer has nothing at "x"' },
      ] } })
      const notes = w.findAll('[data-test="piece-kept"]').map((n) => n.text())
      expect(notes[0]).toMatch(/^Last good reading, 12 minutes? ago\. the source could not be reached$/)
      expect(notes[1]).toBe('Last reading kept. The latest refresh found nothing: the answer has nothing at "x"')
    } finally {
      vi.useRealTimers()
    }
  })

  it('shows the readings before a chart or a table, whatever order the panel was saved in', () => {
    const w = mount(PanelPieces, { props: { pieces: [
      { kind: 'table', title: 'Stations', columns: ['S'], rows: [['a']] },
      { kind: 'number', title: 'Count', number: 100 },
    ] } })
    expect(w.findAll('[data-test="panel-piece"]').map((n) => n.attributes('data-kind'))).toEqual(['number', 'table'])
  })

  it('gives the piece slot the piece\'s own place in the panel, not its place on screen', () => {
    const seen: number[] = []
    mount(PanelPieces, { props: { pieces: [{ kind: 'table', title: 'T', columns: ['S'], rows: [] }, { kind: 'number', title: 'N', number: 1 }] }, slots: { 'piece-extra': (p: { index: number }) => { seen.push(p.index); return '' } } })
    expect(seen).toEqual([1, 0])
  })

  it('shows eight rows of a long table with a Show all, which opens the rest and closes again', async () => {
    const rows = Array.from({ length: 30 }, (_, i) => [`Station ${i}`])
    const w = mount(PanelPieces, { props: { pieces: [{ kind: 'table', title: 'Fuel', columns: ['Station'], rows }] } })
    expect(w.findAll('tbody tr')).toHaveLength(8)
    const toggle = w.get('[data-test="table-more"]')
    expect(toggle.text()).toBe('Show all 30')
    await toggle.trigger('click')
    expect(w.findAll('tbody tr')).toHaveLength(30)
    expect(w.get('[data-test="table-more"]').text()).toBe('Show fewer')
  })

  it('has no Show all for a short table, and draws a missing cell as a dash', () => {
    const w = mount(PanelPieces, { props: { pieces: [{ kind: 'table', title: 'Fuel', columns: ['Station', 'B7'], rows: [['A', '']] }] } })
    expect(w.find('[data-test="table-more"]').exists()).toBe(false)
    expect(w.findAll('td')[1]!.text()).toBe('—')
  })

  it('shows fewer table rows in a small card', () => {
    const rows = Array.from({ length: 30 }, (_, i) => [`S${i}`])
    const w = mount(PanelPieces, { props: { pieces: [{ kind: 'table', title: 'Fuel', columns: ['S'], rows }] }, global: { provide: { [DASHBOARD_CARD_SIZE as symbol]: ref('xs') } } })
    expect(w.findAll('tbody tr')).toHaveLength(3)
  })

  it('lays five readings out in three columns, so one does not sit alone on a line', () => {
    const pieces: PieceView[] = Array.from({ length: 5 }, (_, i) => ({ kind: 'number' as const, title: `N${i}`, number: i }))
    const w = mount(PanelPieces, { props: { pieces } })
    expect(w.get('[data-test="panel-pieces"]').attributes('style')).toContain('--stat-cols: 3')
  })

  it('offers to remove each piece only when asked to, and says which piece by its saved place', async () => {
    const pieces: PieceView[] = [{ kind: 'table', title: 'T', columns: ['S'], rows: [] }, { kind: 'number', title: 'N', number: 1 }]
    expect(mount(PanelPieces, { props: { pieces } }).find('[data-test="piece-remove"]').exists()).toBe(false)
    const w = mount(PanelPieces, { props: { pieces, removable: true } })
    const buttons = w.findAll('[data-test="piece-remove"]')
    expect(buttons.map((b) => b.attributes('aria-label'))).toEqual(['Remove N from the panel (everywhere it is shown)', 'Remove T from the panel (everywhere it is shown)'])
    await buttons[0]!.trigger('click')
    expect(w.emitted('remove')).toEqual([[1]])
  })

  it('does not draw a single piece\'s title when it only repeats the heading above, and still says it to a screen reader', () => {
    const pieces: PieceView[] = [{ kind: 'number', title: 'Rank the 5 largest items by size and sho', number: 1 }]
    const title = (props: Record<string, unknown>) => mount(PanelPieces, { props: { pieces, ...props } }).get('[data-test="piece-title"]').classes()
    expect(title({ heading: 'Rank the 5 largest items by size and show them as a list' })).toContain('sr-only')
    expect(title({ heading: 'Storage' })).not.toContain('sr-only')
    expect(title({})).not.toContain('sr-only')
    expect(title({ heading: pieces[0]!.title, removable: true }), 'the remove control needs its row').not.toContain('sr-only')
    expect(title({ heading: pieces[0]!.title, pieces: [...pieces, ...pieces] }), 'two pieces are told apart by title').not.toContain('sr-only')
  })

  it('reads a true or false as Yes or No, in a text, a list and a table', () => {
    const w = mount(PanelPieces, { props: { pieces: [{ kind: 'text', title: 'Leak', value: 'false' }, { kind: 'list', title: 'L', items: [{ label: 'Door', value: 'true' }] }, { kind: 'table', title: 'T', columns: ['On'], rows: [['true']] }] } })
    expect(w.text()).not.toMatch(/true|false/)
    expect(w.text()).toContain('No')
    expect(w.text()).toContain('Yes')
  })

  it('draws a picture part from its data address, fitted to the card, and never from any other address', () => {
    const data = 'data:image/png;base64,iVBORw0KGgo='
    const w = mount(PanelPieces, { props: { pieces: [{ kind: 'image', title: 'Door', image: data }, { kind: 'image', title: 'Bad', image: 'https://evil.example/x.png' }] } })
    const imgs = w.findAll('img[data-test="piece-image"]')
    expect(imgs).toHaveLength(1)
    expect(imgs[0]!.attributes('src')).toBe(data)
    expect(imgs[0]!.attributes('alt')).toBe('Door')
    expect(imgs[0]!.classes()).toContain('object-contain')
    expect(w.findAll('[data-test="panel-piece"]')[1]!.text()).toContain('not a picture')
  })
})
