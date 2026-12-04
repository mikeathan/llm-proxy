import { describe, expect, it } from 'vitest'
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
    const all = w.findAll('[data-test="panel-piece"]')
    expect(all).toHaveLength(6)
    expect(all[0]!.text()).toContain('41.26')
    expect(all[1]!.text()).toContain('<img src=x onerror=alert(1)>')
    expect(w.find('img').exists()).toBe(false)
    expect(w.get('[data-test="piece-problem"]').text()).toBe('The source did not answer (HTTP 500).')
    expect(all[3]!.text()).toContain('and 3 more')
    expect(all[4]!.find('td').text()).toBe('Hall')
    expect(all[5]!.get('svg').attributes('aria-label')).toBe('Energy: 2 points, from 1 at mon to 3 at tue')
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

  it('keeps showing the last reading when a refresh found nothing, and says so beside it', () => {
    const pieces: PieceView[] = [{ kind: 'number', title: 'Humidity', number: 86, unit: '%', kept: 'the answer has nothing at "data[0].values[0].value"' }]
    const w = mount(PanelPieces, { props: { pieces } })
    expect(w.text()).toContain('86')
    expect(w.find('[data-test="piece-problem"]').exists()).toBe(false)
    expect(w.get('[data-test="piece-kept"]').text()).toContain('nothing at')
  })
})
