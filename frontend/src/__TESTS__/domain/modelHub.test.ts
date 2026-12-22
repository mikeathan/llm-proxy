import { describe, expect, it } from 'vitest'
import { asSentence, copiesOf, isHere, nameOf, downloadOf, downloadPercent, downloadWords, fitTag, folderProblem, memoryWords, modelFacts, otherTask } from '../../domain/modelHub'
import type { ModelDownload } from '../../types/modelHub'

const GB = 1024 ** 3
const download = (d: Partial<ModelDownload> = {}): ModelDownload => ({
  id: 'd1', repo: 'unsloth/Qwen3-8B-GGUF', label: 'Q4_K_M', state: 'running', path: '/models/unsloth/Qwen3-8B-GGUF/q/Qwen3-8B-Q4_K_M.gguf',
  size_bytes: 4 * GB, held_bytes: GB, added_at: '2026-12-22T10:00:00Z', ...d,
})

describe('model hub words', () => {
  it('says "slower" only on a computer that has a faster way', () => {
    expect(fitTag('shared', { gpu_bytes: 16 * GB, shared_bytes: 60 * GB })?.label).toBe('Fits, slower')
    expect(fitTag('shared', { gpu_bytes: 0, shared_bytes: 60 * GB })?.label).toBe('Fits')
    expect(fitTag('gpu', undefined)?.label).toBe('Fits the GPU')
    expect(fitTag('too_big', undefined)?.label).toBe('Too big')
    expect(fitTag(undefined, undefined)).toBeNull()
  })
  it('says nothing about a memory it does not know', () => {
    expect(memoryWords(undefined)).toBe('')
    expect(memoryWords({ gpu_bytes: 0, shared_bytes: 0 })).toBe('')
    expect(memoryWords({ gpu_bytes: 0, shared_bytes: 32 * GB })).not.toContain('graphics')
  })
  it('leaves out facts the publisher did not give', () => {
    expect(modelFacts({})).toBe('')
    expect(modelFacts({ parameters: 8e9 })).toMatch(/parameters$/)
  })
  it('names a task only when it is not chatting', () => {
    expect(otherTask('text-to-image')).toBe('text to image')
    expect(otherTask('image-text-to-text')).toBe('')
    expect(otherTask(undefined)).toBe('')
  })
  it('tells speed and time left only while the speed is known', () => {
    expect(downloadWords(download({ bytes_per_second: GB / 8 }))).toMatch(/\/s · .*24s.* left$/)
    expect(downloadWords(download())).not.toContain('left')
    expect(downloadWords(download({ state: 'stopped' }))).toMatch(/^Paused/)
  })
  it('never shows 100% early, nor divides by nothing', () => {
    expect(downloadPercent({ held_bytes: 999, size_bytes: 1000 })).toBe(99)
    expect(downloadPercent({ held_bytes: 0, size_bytes: 0 })).toBe(0)
  })
  it('finds the download of a file, not of one with a similar name', () => {
    const list = [download()]
    expect(downloadOf(list, 'unsloth/Qwen3-8B-GGUF', { id: 'q/Qwen3-8B-Q4_K_M.gguf' })).toBe(list[0])
    expect(downloadOf(list, 'unsloth/Qwen3-8B-GGUF', { id: 'Qwen3-8B-Q4_K_M.gguf' })).toBeUndefined()
    expect(downloadOf(list, 'other/Qwen3-8B-GGUF', { id: 'q/Qwen3-8B-Q4_K_M.gguf' })).toBeUndefined()
  })
  it('gives the command only where a command helps', () => {
    const folder = { path: '/models', free_bytes: 0 }
    expect(folderProblem({ ...folder, state: 'ready' }, 'svc')).toBeNull()
    expect(folderProblem(undefined, undefined)).toBeNull()
    expect(folderProblem({ ...folder, state: 'unset' }, 'svc')?.command).toBeUndefined()
    const p = folderProblem({ ...folder, state: 'denied' }, 'svc')!
    expect(p.command).toBe('sudo ./setup.sh access')
    expect(p.body).toContain('“svc”')
  })
  it('knows a repository by its folder, not by part of a name', () => {
    expect(isHere(['/m/a/b/x.gguf'], 'a/b')).toBe(true)
    expect(isHere(['/m/a/bc/x.gguf', ''], 'a/b')).toBe(false)
  })
  it('leaves the format off a name', () => {
    expect(nameOf('unsloth/Qwen3-8B-GGUF')).toBe('Qwen3-8B')
    expect(nameOf('a/gguf-tools')).toBe('gguf-tools')
  })
  it('leaves the packing off a name to look for copies', () => {
    expect(copiesOf('google/gemma-4-12b-it-qat-q4_0-gguf')).toBe('gemma-4-12b-it')
    expect(copiesOf('a/Llama-3.2-3B-Instruct-Q4_K_M-GGUF')).toBe('Llama-3.2-3B-Instruct')
    expect(copiesOf('a/Qwen3-8B')).toBe('Qwen3-8B')
  })
  it('makes a sentence of a refusal', () => {
    expect(asSentence('the folder is full')).toBe('The folder is full.')
    expect(asSentence('Done!')).toBe('Done!')
    expect(asSentence('')).toBe('')
  })
})
