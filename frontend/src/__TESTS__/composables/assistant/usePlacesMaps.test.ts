import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { usePlacesMaps } from '../../../composables/assistant/usePlacesMaps'

const storage = () => {
  const kept = new Map<string, string>()
  return { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v), removeItem: (k: string) => void kept.delete(k), kept } as unknown as Storage & { kept: Map<string, string> }
}
const card = (id: unknown = 'abcdef12') => ({ kind: 'places_map', data: { id } }) as never

describe('usePlacesMaps', () => {
  it('shows a map in its own chat only, and once', () => {
    const chat = ref<string | null>('a')
    const m = usePlacesMaps(chat, storage())
    m.offer('a', card())
    m.offer('a', card())
    expect(m.visible.value.map((c) => c.id)).toEqual(['abcdef12'])
    chat.value = 'b'
    expect(m.visible.value).toEqual([])
  })

  it('takes nothing that is not the id of a kept result', () => {
    const m = usePlacesMaps(ref('a'), storage())
    for (const bad of ['../pins', '', 7, null, 'ABCDEF12', 'a'.repeat(65)]) m.offer('a', card(bad))
    m.offer('a', { kind: 'panel', data: { id: 'abcdef12' } } as never)
    expect(m.visible.value).toEqual([])
  })

  it('keeps a hidden map hidden when the chat is loaded again', async () => {
    const s = storage()
    const m = usePlacesMaps(ref('a'), s)
    m.offer('a', card())
    m.dismiss(m.visible.value[0]!.key)
    m.offer('a', card())
    expect(m.visible.value).toEqual([])
    await nextTick() // what is kept is written after the change
    const again = usePlacesMaps(ref('a'), s)
    again.offer('a', card())
    expect(again.visible.value).toEqual([])
  })

  it('stores no position, even when one is sent', () => {
    const s = storage()
    const m = usePlacesMaps(ref('a'), s)
    m.offer('a', { kind: 'places_map', data: { id: 'abcdef12', lat: 48.8584, lon: 2.2945, around: 'Home' } } as never)
    expect(JSON.stringify(m.cards.value)).not.toMatch(/48\.8|2\.29|Home/)
  })
})
