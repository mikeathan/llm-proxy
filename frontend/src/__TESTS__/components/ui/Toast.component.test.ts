import { describe, expect, it, beforeEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import Toast from '../../../components/ui/Toast.vue'
import { useToast } from '../../../composables/useToast'

describe('Toast', () => {
  beforeEach(() => {
    useToast().toasts.value = []
  })

  it('announces toasts through a polite live region, errors assertively', async () => {
    const w = mount(Toast, { global: { stubs: { Icon: true } } })
    const region = w.get('[aria-live="polite"]')
    const toast = useToast()
    toast.success('Settings saved')
    toast.error('Could not save: disk full')
    await nextTick()
    expect(region.text()).toContain('Settings saved')
    expect(w.get('[role="alert"]').text()).toContain('disk full')
    expect(w.findAll('[role="alert"]')).toHaveLength(1)
  })

  it('dismisses a toast from its named button', async () => {
    const w = mount(Toast, { global: { stubs: { Icon: true } } })
    useToast().info('Restart requested')
    await nextTick()
    await w.get('button[aria-label="Dismiss notification"]').trigger('click')
    expect(w.text()).not.toContain('Restart requested')
  })

  it('offers one action, removes the notice first and then runs it', async () => {
    const w = mount(Toast, { global: { stubs: { Icon: true } } })
    const run = vi.fn()
    useToast().undoable('Panel deleted', run)
    await nextTick()
    await w.get('[data-test="toast-action"]').trigger('click')
    expect(w.text()).not.toContain('Panel deleted')
    expect(run).toHaveBeenCalledTimes(1)
  })

  it('stays while the pointer is on it and leaves a few seconds after', async () => {
    vi.useFakeTimers()
    try {
      const w = mount(Toast, { global: { stubs: { Icon: true } } })
      useToast().undoable('Source removed', vi.fn())
      await nextTick()
      await w.get('[data-test="toast-action"]').element.parentElement!.dispatchEvent(new MouseEvent('mouseenter'))
      vi.advanceTimersByTime(60000)
      await nextTick()
      expect(w.text()).toContain('Source removed')
      await w.get('[data-test="toast-action"]').element.parentElement!.dispatchEvent(new MouseEvent('mouseleave'))
      vi.advanceTimersByTime(4100)
      await nextTick()
      expect(w.text()).not.toContain('Source removed')
    } finally {
      vi.useRealTimers()
    }
  })
})
