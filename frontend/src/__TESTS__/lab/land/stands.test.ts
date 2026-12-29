import { BoxGeometry, type InstancedMesh, type MeshStandardMaterial } from 'three'
import { describe, expect, it } from 'vitest'
import { standsOf } from '../../../lab/land/stands'

/** The vertex shader a stand is drawn with, and what it is told of the view. */
function drawnWith() {
  const stands = standsOf<'tree'>(100)
  const stand = stands.add('tree', { near: new BoxGeometry(), far: new BoxGeometry() }, 1, 1)!
  const shader = { uniforms: {} as Record<string, unknown>, vertexShader: '#include <common>\n#include <color_vertex>\n#include <begin_vertex>', fragmentShader: '' }
  const material = (stand.near as InstancedMesh).material as MeshStandardMaterial
  material.onBeforeCompile(shader as never, null as never)
  return shader
}

describe('what stands about, seen from near', () => {
  it('is not taken away for standing before what is looked at', () => {
    expect(Object.keys(drawnWith().uniforms)).not.toContain('aim')
  })

  it('is taken away only about its crown and trunk, where the camera would be inside it', () => {
    expect(drawnWith().vertexShader).toContain('smoothstep(0.35, 0.45, distance(eye, root + vec3(0.0, level1, 0.0)) / high1)')
  })
})
