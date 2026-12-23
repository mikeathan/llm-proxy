import { describe, it, expect } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '../../../router'
import AdminHeader from '../../../components/layout/AdminHeader.vue'
import { PRODUCT_NAME } from '../../../config/brand'

async function mountAt(path: string, mobile: boolean) {
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  const wrapper = mount(AdminHeader, {
    props: { mobile },
    global: { plugins: [router], stubs: {
        Icon: true,
        RunActivityPill: { template: '<div data-test="run-pill" />' },
        HostStats: { template: '<div data-test="host-stats" />' },
      }, },
  })
  await flushPromises()
  return wrapper
}

describe('AdminHeader (top strip)', () => {
  it('shows the page title and the run pill on every destination', async () => {
    for (const [path, title] of [['/dashboard', 'Dashboard'], ['/workspaces/ws/files', 'Workspaces'], ['/workspaces/ws/assistant', 'Assistant'], ['/nope', 'Not found']]) {
      const wrapper = await mountAt(path!, false)
      expect(wrapper.get('[aria-current="page"]').text()).toBe(title)
      expect(wrapper.find('[data-test="run-pill"]').exists()).toBe(true)
    }
  })

  it('keeps the host stats and the run pill on the Assistant page, without the workspace switch (ADR-0168)', async () => {
    const wrapper = await mountAt('/workspaces/ws/assistant', false)
    expect(wrapper.find('[data-test="host-stats"]').exists()).toBe(true)
    expect(wrapper.findComponent({ name: 'WorkspaceSwitcher' }).exists()).toBe(false)
    expect(wrapper.find('[data-test="run-pill"]').exists()).toBe(true)
  })

  it('shows the host stats on the other destinations, between the title and the shell actions', async () => {
    for (const path of ['/dashboard', '/workspaces/ws/files', '/automations']) {
      const wrapper = await mountAt(path, false)
      const order = ['[aria-current="page"]', '[data-test="host-stats"]', '[data-test="run-pill"]'].map((sel) => wrapper.html().indexOf(wrapper.get(sel).html()))
      expect(order).toEqual([...order].sort((a, b) => a - b))
    }
  })

  it('on a phone hides the page title visually (the tab bar shows where you are) but keeps it for screen readers', async () => {
    const phone = await mountAt('/workspaces/ws/assistant', true)
    expect(phone.get('nav[aria-label="Breadcrumb"]').classes()).toContain('sr-only')
    expect(phone.get('[aria-current="page"]').text()).toBe('Assistant')
    const desktop = await mountAt('/workspaces/ws/assistant', false)
    expect(desktop.get('nav[aria-label="Breadcrumb"]').classes()).not.toContain('sr-only')
  })

  it('leaves the brand to the rail on desktop', async () => {
    const wrapper = await mountAt('/dashboard', false)
    expect(wrapper.text()).not.toContain(PRODUCT_NAME)
  })

  it('on mobile, shows the brand, linked home, in place of the hidden rail', async () => {
    const wrapper = await mountAt('/dashboard', true)
    expect(wrapper.text()).toContain(PRODUCT_NAME)
    expect(wrapper.get('a[aria-label$="home"]').attributes('href')).toBe('/dashboard')
    expect(wrapper.find('[data-test="drawer-toggle"]').exists()).toBe(false)
  })
})
