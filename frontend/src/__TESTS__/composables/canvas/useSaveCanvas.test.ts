import { beforeEach, describe, expect, it, vi } from 'vitest'

const { write, toast } = vi.hoisted(() => ({ write: vi.fn(), toast: { success: vi.fn(), error: vi.fn() } }))
vi.mock('../../../services/automation/dispatcherService', () => ({ DispatcherService: { writeWorkspaceFile: write } }))
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

import { useSaveCanvas } from '../../../composables/canvas/useSaveCanvas'

// Save writes the source to canvases/<key><suffix> and nothing else: no dashboard card, so nothing to roll back.
describe('useSaveCanvas', () => {
  beforeEach(() => { write.mockReset(); toast.success.mockReset(); toast.error.mockReset() })

  it('writes the source to a file of its kind in the canvases folder of the workspace, and says where', async () => {
    write.mockResolvedValue(undefined)
    const path = await useSaveCanvas(() => 'ws-1').save({ kind: 'scene', source: '{"objects":[]}' })
    expect(path).toMatch(/^canvases\/[a-z0-9]{8}\.scene\.json$/)
    expect(write).toHaveBeenCalledWith('ws-1', path, '{"objects":[]}')
    expect(toast.success).toHaveBeenCalledWith(expect.stringContaining(path as string))
  })
  it('uses the suffix of each kind', async () => {
    write.mockResolvedValue(undefined)
    const { save } = useSaveCanvas(() => 'ws')
    expect(await save({ kind: 'svg', source: '<svg/>' })).toMatch(/\.svg$/)
    expect(await save({ kind: 'mermaid', source: 'flowchart TD' })).toMatch(/\.mmd$/)
  })
  it('says it failed and answers null when the write is refused', async () => {
    write.mockRejectedValue(new Error('disk full'))
    expect(await useSaveCanvas(() => 'ws').save({ kind: 'svg', source: '<svg/>' })).toBeNull()
    expect(toast.error).toHaveBeenCalled()
    expect(toast.success).not.toHaveBeenCalled()
  })
})
