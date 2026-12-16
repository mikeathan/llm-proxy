import { beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick } from 'vue'
import type { AuthStatus } from '../../../types/auth'
import { useAuth } from '../../../composables/auth/useAuth'
import { useReloadOnSignIn } from '../../../composables/auth/useReloadOnSignIn'

const status = (authenticated: boolean): AuthStatus => ({ set_up: true, setup_open: false, authenticated, elevated: false, encrypted: false })

beforeEach(() => {
  useAuth().status.value = null
})

function watching() {
  const load = vi.fn()
  effectScope().run(() => useReloadOnSignIn(load))
  return load
}

describe('useReloadOnSignIn', () => {
  it('reloads when the person signs in after the app mounted signed out', async () => {
    const load = watching()
    useAuth().status.value = status(false)
    await nextTick()
    useAuth().status.value = status(true)
    await nextTick()
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('does not reload for the first status read of an already signed-in session', async () => {
    const load = watching()
    useAuth().status.value = status(true)
    await nextTick()
    expect(load).not.toHaveBeenCalled()
  })

  it('does not reload on sign-out', async () => {
    useAuth().status.value = status(true)
    const load = watching()
    useAuth().status.value = status(false)
    await nextTick()
    expect(load).not.toHaveBeenCalled()
  })
})
