import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '../../../../router'
import { memoryStorage } from '../../../helpers/memoryStorage'
import ChatDrawer from '../../../../components/AgentIde/assistant/ChatDrawer.vue'

let w: VueWrapper | null = null
beforeEach(() => vi.stubGlobal('localStorage', memoryStorage()))
afterEach(() => {
  w?.unmount()
  w = null
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})

async function open() {
  const router = createAppRouter(createMemoryHistory())
  await router.push('/workspaces/ws/assistant')
  w = mount(ChatDrawer, {
    props: { title: 'Menu' },
    slots: { newChat: '<button data-test="new">New chat</button>', default: '<p data-test="chats">Chats</p>' },
    global: { plugins: [router], stubs: { Icon: true } },
    attachTo: document.body,
  })
  await flushPromises()
  return w
}

describe('ChatDrawer', () => {
  it('is one menu: New chat, the pages with the rest under More, the chats, and Settings', async () => {
    const m = await open()
    expect(m.get('[role="dialog"]').attributes('aria-label')).toBe('Menu')
    expect(m.find('[data-test="new"]').exists()).toBe(true)
    expect(m.find('[data-test="chats"]').exists()).toBe(true)
    expect(m.find('[data-destination="dashboard"]').exists()).toBe(true)
    expect(m.find('[data-destination="models"]').exists()).toBe(false)
    await m.get('[data-test="sidebar-more"]').trigger('click')
    expect(m.find('[data-destination="models"]').exists()).toBe(true)
    expect(m.findAll('[data-destination="settings"]')).toHaveLength(1)
  })

  it('takes the focus, keeps Tab inside, and closes on Escape and its button', async () => {
    const m = await open()
    const close = m.get('button[aria-label="Hide conversations"]')
    expect(document.activeElement).toBe(close.element)
    await m.get('[role="dialog"]').trigger('keydown', { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(m.get('[data-destination="settings"]').element)
    await m.get('[role="dialog"]').trigger('keydown', { key: 'Escape' })
    await close.trigger('click')
    expect(m.emitted('close')).toHaveLength(2)
  })
})
