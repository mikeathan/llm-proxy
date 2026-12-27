import { describe, expect, it } from 'vitest'
import { blobToBase64 } from '../../utils/base64'

describe('blobToBase64', () => {
  it('writes any bytes, also more than one call takes', async () => {
    const bytes = Uint8Array.from({ length: 100_000 }, (_v, i) => i % 256)
    expect(await blobToBase64(new Blob([bytes]))).toBe(Buffer.from(bytes).toString('base64'))
    expect(await blobToBase64(new Blob([]))).toBe('')
  })
})
