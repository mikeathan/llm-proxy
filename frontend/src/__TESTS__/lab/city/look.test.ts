import { Color, MeshStandardMaterial } from 'three'
import { describe, expect, it } from 'vitest'
import { lookOf, tableOf } from '../../../lab/city/look'

describe('the windows of a near house', () => {
  it('look into a room worked out behind the pane, only where one is near enough to see it', () => {
    const walls = lookOf(tableOf(1), { top: new Color(), horizon: new Color() }, 1).walls as MeshStandardMaterial
    const shader = { uniforms: {}, vertexShader: '#include <common>\n#include <begin_vertex>', fragmentShader: '#include <common>\n#include <color_fragment>\n#include <roughnessmap_fragment>\n#include <opaque_fragment>' }
    walls.onBeforeCompile(shader as never, null as never)
    expect(shader.fragmentShader).toContain('vec3 roomBehind(')
    expect(shader.fragmentShader).toMatch(/if \(near2 > 0\.0\)[^\n]*roomBehind\(/)
  })
})
