import { BackSide, BoxGeometry, DataTexture, DoubleSide, Mesh, MeshStandardMaterial, ShaderMaterial } from 'three'
import { describe, expect, it } from 'vitest'
import { unshaded } from '../../../lab/stage/unshaded'

const of = (material: MeshStandardMaterial | ShaderMaterial, data: object = {}) => Object.assign(new Mesh(new BoxGeometry(), material), { userData: data })

describe('what the shading of a resting picture leaves out', () => {
  it('keeps solids, those the weather lies on too', () => {
    const wet = new MeshStandardMaterial({ userData: { weather: true } })
    wet.onBeforeCompile = () => {}
    expect([of(new MeshStandardMaterial()), of(wet), of(new MeshStandardMaterial({ side: DoubleSide }))].map(unshaded)).toEqual([false, false, false])
  })
  it('leaves out what would be shaded where or as it is not drawn', () => {
    const bent = new MeshStandardMaterial()
    bent.onBeforeCompile = () => {}
    const out = [
      of(new MeshStandardMaterial(), { backdrop: true }), of(new MeshStandardMaterial({ transparent: true })), of(new MeshStandardMaterial({ wireframe: true })),
      of(new MeshStandardMaterial({ side: BackSide })), of(new MeshStandardMaterial({ alphaTest: 0.5 })), of(new MeshStandardMaterial({ alphaMap: new DataTexture() })), of(bent), of(new ShaderMaterial()),
      of(new MeshStandardMaterial(), { water: true }),
    ]
    expect(out.map(unshaded)).toEqual(out.map(() => true))
  })
})
