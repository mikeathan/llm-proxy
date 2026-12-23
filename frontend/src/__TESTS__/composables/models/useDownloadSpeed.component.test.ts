import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'

const api = vi.hoisted(() => ({ speed: vi.fn(), setSpeed: vi.fn() }))
vi.mock('../../../services/modelHubService', () => ({ ModelHubService: api }))
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() }
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))
import { useDownloadSpeed } from '../../../composables/models/useDownloadSpeed'

const GENTLE = { gentle: true, gentle_bytes_per_second: 5 * 1024 * 1024 }

async function setup() {
  let c!: ReturnType<typeof useDownloadSpeed>
  mount(defineComponent({ setup() { c = useDownloadSpeed(); return () => null } }))
  await flushPromises()
  return c
}

describe('useDownloadSpeed', () => {
  beforeEach(() => { vi.clearAllMocks(); api.speed.mockResolvedValue(GENTLE) })

  it('reads the setting and saves a change', async () => {
    const c = await setup()
    expect(c.speed.value).toEqual(GENTLE)
    api.setSpeed.mockResolvedValue({ ...GENTLE, gentle: false })
    await c.setGentle(false)
    expect(api.setSpeed).toHaveBeenCalledWith(false)
    expect(c.speed.value?.gentle).toBe(false)
  })
  it('keeps the old setting when the change is refused, and says so', async () => {
    const c = await setup()
    api.setSpeed.mockRejectedValue(new Error('disk full'))
    await c.setGentle(false)
    expect(c.speed.value?.gentle).toBe(true)
    expect(c.saving.value).toBe(false)
    expect(toast.error).toHaveBeenCalledTimes(1)
  })
  it('offers nothing when the setting cannot be read', async () => {
    api.speed.mockRejectedValue(new Error('404'))
    expect((await setup()).speed.value).toBeNull()
    expect(toast.error).not.toHaveBeenCalled()
  })
})
