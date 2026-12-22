import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import CardCatalogue from '../../../components/dashboard/CardCatalogue.vue'
import { useAskPanel } from '../../../composables/ui/useAskPanel'
import type { DashboardCardDef } from '../../../types/dashboard'

const def = (id: string, title: string, source: string) => ({ id, title, source }) as unknown as DashboardCardDef
const mountIt = () => mount(CardCatalogue, {
  props: { defs: [def('a', 'Garden', 'agents'), def('b', 'Runs', 'automations')], onBoard: new Set<string>(['b']) },
  global: { stubs: { Icon: true, RouterLink: { template: '<a><slot /></a>' } } },
})

describe('CardCatalogue', () => {
  beforeEach(() => { useAskPanel().hide(); useAskPanel().pending.value = '' })

  it('finds a card by its name, drops the empty groups, and says when none matches', async () => {
    const w = mountIt()
    await w.get('[data-test="catalogue-search"] input').setValue(' GAR')
    expect(w.findAll('li').map((l) => l.attributes('data-test'))).toEqual(['catalogue-a'])
    expect(w.findAll('section')).toHaveLength(1)
    await w.get('[data-test="catalogue-search"] input').setValue('zzz')
    expect(w.find('[data-test="catalogue-none-match"]').exists()).toBe(true)
  })

  it('Build a widget closes the list and begins the sentence in the assistant', async () => {
    const w = mountIt()
    await w.get('[data-test="catalogue-build-widget"]').trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    expect(useAskPanel().open.value).toBe(true)
    expect(useAskPanel().pending.value).toBe('Build a widget that ')
  })
})
