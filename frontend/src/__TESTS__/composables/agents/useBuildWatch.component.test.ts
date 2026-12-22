import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, KeepAlive, ref } from 'vue'
import { useBuildWatch } from '../../../composables/agents/useBuildWatch'
import { HttpError } from '../../../services/httpClient'

const scripts = vi.hoisted(() => ({ build: vi.fn(), cancel: vi.fn() }))
vi.mock('../../../services/agents/scriptsService', () => ({ ScriptsService: scripts }))
const follow = vi.hoisted(() => ({ holdBuild: vi.fn(), releaseBuild: vi.fn(), markFollowed: vi.fn() }))
vi.mock('../../../composables/agents/buildFollow', () => follow)

const Card = defineComponent({
  setup() {
    const w = useBuildWatch({ id: 'b1', conversationId: 'c1', workspace: 'ws', title: 'Sum', builds: 'script' }, { idle: () => false })
    return () => h('p', `${w.state.value} ${w.minutesLeft.value}`)
  },
})

describe('useBuildWatch', () => {
  beforeEach(() => { vi.resetAllMocks(); vi.useFakeTimers() })
  afterEach(() => vi.useRealTimers())

  it('counts down how long a finished build is kept and sees when it is gone', async () => {
    scripts.build.mockResolvedValueOnce({ state: 'ready', expires_in_seconds: 150 }).mockRejectedValue(new HttpError('gone', '', 404))
    const w = mount(Card)
    await flushPromises()
    expect(w.text()).toBe('ready 3')
    await vi.advanceTimersByTimeAsync(60000)
    expect(w.text()).toBe('ready 2')
    await vi.advanceTimersByTimeAsync(120000)
    expect(w.text()).toContain('gone')
    w.unmount()
  })

  it('hands a running build over while its page is kept in the background, and takes it back', async () => {
    scripts.build.mockResolvedValue({ state: 'building' })
    const on = ref(true)
    const w = mount(defineComponent({ setup: () => () => h(KeepAlive, null, { default: () => (on.value ? h(Card) : h('i')) }) }))
    await flushPromises()
    expect(follow.holdBuild).toHaveBeenCalledTimes(1)
    on.value = false
    await flushPromises()
    expect(follow.releaseBuild).toHaveBeenCalledWith(expect.objectContaining({ id: 'b1' }), true)
    const asked = scripts.build.mock.calls.length
    await vi.advanceTimersByTimeAsync(20000)
    expect(scripts.build).toHaveBeenCalledTimes(asked)
    on.value = true
    await flushPromises()
    expect(follow.holdBuild).toHaveBeenCalledTimes(2)
    w.unmount()
    expect(follow.releaseBuild).toHaveBeenCalledTimes(2)
  })
})
