import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { WIDGET_DRAFT_KIND, useWidgetDrafts } from '../../../composables/assistant/useWidgetDrafts'
import { memoryStorage } from '../../helpers/memoryStorage'
import type { ToolCardPayload } from '../../../types/panels'

const data = (over: Record<string, unknown> = {}) => ({ build: 'b1', title: 'Calculator', request: 'a calculator', ...over })
const card = (d: unknown, kind = WIDGET_DRAFT_KIND): ToolCardPayload => ({ kind, data: d, workspace_id: 'ws' })

describe('useWidgetDrafts', () => {
  it('shows one card per build in the conversation on screen, and a replayed event adds nothing', () => {
    const { offer, visible, cards } = useWidgetDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    offer('a', card(data()))
    offer('b', card(data({ build: 'b2' })))
    expect(cards.value).toHaveLength(2)
    expect(visible.value.map((c) => c.build)).toEqual(['b1'])
  })

  it('draws only the kind it knows and only data of the checked shape', () => {
    const { offer, cards } = useWidgetDrafts(ref('a'), memoryStorage())
    offer('a', card(data(), 'script_draft'))
    for (const bad of [null, '<b>x</b>', data({ build: '' }), data({ title: 5 }), data({ request: null }), data({ replaces: {} })]) offer('a', card(bad))
    expect(cards.value).toHaveLength(0)
  })

  it('keeps the widget a build replaces, and never code sent with the card', () => {
    const { offer, cards } = useWidgetDrafts(ref('a'), memoryStorage())
    offer('a', card(data({ replaces: 'calc', replaces_title: 'My calculator', code: '<script>x</script>' })))
    expect(cards.value[0]).toMatchObject({ replaces: 'calc', replaces_title: 'My calculator' })
    expect(cards.value[0]).not.toHaveProperty('code')
  })

  it('keeps the exact calls of its readings, and refuses the whole card when one cannot be shown', () => {
    const { offer, cards } = useWidgetDrafts(ref('a'), memoryStorage())
    const readings = [{ kind: 'image', title: 'Camera', tool: 'source__cam', args: { read: 'still' } }]
    offer('a', card(data({ readings, every: 120, replaces: 'cam', replaces_reads: true })))
    expect(cards.value[0]).toMatchObject({ readings, every: 120, replaces_reads: true })
    for (const bad of ['x', [{ kind: 'number', title: 'No tool' }], [...readings, { kind: 'script', title: 'x', tool: 'y' }]]) offer('a', card(data({ build: 'b9', readings: bad })))
    expect(cards.value).toHaveLength(1)
  })

  it('Not now stays said for that build, and an added card stays added across a reload', async () => {
    const storage = memoryStorage()
    const first = useWidgetDrafts(ref('a'), storage)
    first.offer('a', card(data()))
    first.markAdded('a|ws|b1')
    await nextTick()
    const again = useWidgetDrafts(ref('a'), storage)
    expect(again.visible.value[0].added).toBe(true)
    again.dismiss('a|ws|b1')
    again.offer('a', card(data()))
    expect(again.cards.value).toHaveLength(0)
  })

  it('a failed change tried again is still that change, with the way back', () => {
    const { offer, rebuild, retry, cards } = useWidgetDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    rebuild('a|ws|b1', 'b2', 'make it red')
    retry('a|ws|b2', 'b3')
    expect(cards.value).toHaveLength(1)
    expect(cards.value[0]).toMatchObject({ key: 'a|ws|b3', build: 'b3', before: 'b1', change: 'make it red' })
  })

  it('goes on with the build of a change, can go back to the one before, and a replayed event brings neither back twice', () => {
    const { offer, rebuild, goBack, cards } = useWidgetDrafts(ref('a'), memoryStorage())
    offer('a', card(data({ replaces: 'calc', replaces_title: 'My calculator' })))
    rebuild('a|ws|b1', 'b2', 'make it red')
    offer('a', card(data()))
    expect(cards.value).toHaveLength(1)
    expect(cards.value[0]).toMatchObject({ key: 'a|ws|b2', build: 'b2', before: 'b1', change: 'make it red', replaces: 'calc' })
    goBack('a|ws|b2')
    expect(cards.value).toHaveLength(1)
    expect(cards.value[0]).toMatchObject({ key: 'a|ws|b1', build: 'b1', replaces: 'calc' })
    expect(cards.value[0]).not.toHaveProperty('before')
  })
})
