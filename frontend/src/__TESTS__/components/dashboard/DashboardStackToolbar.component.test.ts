import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import DashboardStackToolbar from '../../../components/dashboard/DashboardStackToolbar.vue'
import { CARD_DEFS } from '../../../components/dashboard/cardRegistry'
import type { DashboardBoard } from '../../../types/dashboard'

const defs = new Map(CARD_DEFS.map((d) => [d.id, d]))
const board = (id: string, cards: string[]): DashboardBoard => ({ id, name: id, cards: cards.map((c) => ({ id: c, cols: 12, rows: 1 })) })
const mountFor = (b: DashboardBoard) => mount(DashboardStackToolbar, { props: { board: b, defs } })
const hasSwitch = (w: ReturnType<typeof mountFor>) => w.find('[data-test="detail-toggle"]').exists()

describe('DashboardStackToolbar', () => {
  it('shows nothing on the Newsroom, even when a layout saved long ago lists network cards on it', () => {
    expect(mountFor(board('newsroom', ['newsroom-brief', 'network-findings'])).find('[data-test="stack-toolbar"]').exists()).toBe(false)
  })

  it('offers the technical detail where a card changes with it', () => {
    const w = mountFor(board('network-devices', ['network-devices']))
    expect(hasSwitch(w)).toBe(true)
    expect(hasSwitch(mountFor(board('radio', ['radio-around'])))).toBe(true)
  })

  it('keeps only Help on a Network board with nothing to switch, and nothing on a Radio board like that', () => {
    const overview = mountFor(board('network', ['network-overview']))
    expect(hasSwitch(overview)).toBe(false)
    expect(overview.find('[aria-label]').exists()).toBe(true)
    expect(mountFor(board('radio', ['radio-sensors', 'radio-manage'])).find('[data-test="stack-toolbar"]').exists()).toBe(false)
  })
})
