import { describe, expect, it } from 'vitest'
import { canvasCount, canvasPinPath, canvasPlacement, imagePlacement, isCanvasCard, withCanvasCard } from '../../domain/canvas'
import { reconcile } from '../../domain/dashboard'
import type { DashboardLayout } from '../../types/dashboard'

const home = (cards: DashboardLayout['boards'][number]['cards'] = []): DashboardLayout => ({ boards: [{ id: 'home', name: 'Home', cards }] })

describe('canvas cards', () => {
  it('names the file by kind and the card by prefix', () => {
    expect(canvasPinPath('ab12', 'mermaid')).toBe('canvases/ab12.mmd')
    expect(canvasPinPath('ab12', 'scene')).toBe('canvases/ab12.scene.json')
    expect(isCanvasCard('canvas-ab12')).toBe(true)
    expect(isCanvasCard('canvas-')).toBe(false)
    expect(isCanvasCard('panel-x')).toBe(false)
  })
  it('adds a card with its reference to the end of Home', () => {
    const out = withCanvasCard(home([{ id: 'weather', cols: 4, rows: 1 }]), canvasPlacement('ab12', 'svg', 'assistant'))
    expect(out.ok && out.layout.boards[0]!.cards.map((c) => c.id)).toEqual(['weather', 'canvas-ab12'])
    expect(out.ok && out.layout.boards[0]!.cards[1]!.canvas).toEqual({ kind: 'svg', title: 'SVG picture', workspace: 'assistant', path: 'canvases/ab12.svg' })
  })
  it('an image card keeps a reference to the file as it is, titled by the file name and cut to the server\'s 40 characters', () => {
    const p = imagePlacement('ab12', 'assistant', 'photos/front-door.png')
    expect(p.id).toBe('canvas-ab12')
    expect(p.canvas).toEqual({ kind: 'image', title: 'front-door.png', workspace: 'assistant', path: 'photos/front-door.png' })
    expect(imagePlacement('k', 'assistant', `${'a'.repeat(60)}.png`).canvas!.title).toHaveLength(40)
  })
  it('refuses at the canvas limit and when there is no Home', () => {
    let layout = home()
    for (let i = 0; i < 8; i++) {
      const out = withCanvasCard(layout, canvasPlacement(`k${i}`, 'svg', 'assistant'))
      expect(out.ok).toBe(true)
      if (out.ok) layout = out.layout
    }
    expect(canvasCount(layout)).toBe(8)
    expect(withCanvasCard(layout, canvasPlacement('k9', 'svg', 'assistant')).ok).toBe(false)
    expect(withCanvasCard({ boards: [] }, canvasPlacement('k', 'svg', 'a')).ok).toBe(false)
  })
  it('keeps a canvas card through reconcile, and drops one that lost its reference', () => {
    const withRef = canvasPlacement('ab12', 'svg', 'assistant')
    const bare = { id: 'canvas-zz', cols: 6 as const, rows: 1 as const }
    const out = reconcile(home([withRef, bare]), new Set())
    expect(out.boards[0]!.cards.map((c) => c.id)).toEqual(['canvas-ab12'])
    expect(out.boards[0]!.cards[0]!.canvas?.path).toBe('canvases/ab12.svg')
  })
})
