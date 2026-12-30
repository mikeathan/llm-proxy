import { CustomBlending, DoubleSide, DstColorFactor, type Material, type Mesh, type Object3D, type PerspectiveCamera, type Scene, ShaderMaterial, type Side, type WebGLRenderer, ZeroFactor } from 'three'
import { GTAOPass } from 'three/examples/jsm/postprocessing/GTAOPass.js'
import { unshaded } from './unshaded'
import type { SceneRig } from '../../types/canvas'

// The shade where things meet, for a picture that stands still (rest.ts). It is multiplied onto the picture as it was drawn, so that nothing else of it changes
// as it comes to rest: not a colour, not the background and not an edge.

/** The reach of the shade on the screen, the depth of what throws it as a share of how far off the camera stands, and how dark it is laid on. */
const [REACH, DEEP, STRENGTH] = [0.12, 0.015, 0.7]
/** How much nearer than the shape it was worked out for the shade is laid, in depth: it is that shape's own place on the screen, give or take a hair. */
const HAIR = 2e-5

/** Lays the shade only where the picture shows what it was worked out on: whatever stands in front, and was left out of the shading, has a nearer depth there. */
const overlay = () => new ShaderMaterial({
  uniforms: { shade: { value: null }, depth: { value: null }, strength: { value: STRENGTH } },
  vertexShader: 'varying vec2 at; void main() { at = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }',
  fragmentShader: `uniform sampler2D shade; uniform sampler2D depth; uniform float strength; varying vec2 at;
void main() {
  float far = texture2D(depth, at).x;
  if (far >= 1.0) discard;
  gl_FragDepth = far - ${HAIR.toFixed(6)};
  gl_FragColor = vec4(mix(vec3(1.0), texture2D(shade, at).rgb, strength), 1.0);
}`,
  // Multiplied onto what is there.
  blending: CustomBlending, blendSrc: DstColorFactor, blendDst: ZeroFactor, depthWrite: false,
})

/** Draws the shapes once more for their depth, and lays the shade on what is on the screen, whose depths are those of the picture just drawn. */
export function shade(gl: WebGLRenderer, scene: Scene, camera: PerspectiveCamera, width: number, height: number, off: () => number): SceneRig {
  const pixel = () => gl.getPixelRatio()
  const pass = new GTAOPass(scene, camera, width * pixel(), height * pixel())
  // It works out the shade and shows nothing by itself.
  pass.output = GTAOPass.OUTPUT.Off
  // Its reach is counted on the screen: a fixed one in the world's units is under a pixel far off, where flat ground then shades itself in a wide band.
  pass.updateGtaoMaterial({ screenSpaceRadius: true, radius: REACH })
  const own = pass as unknown as { normalMaterial: Material & { side: Side }; depthTexture: unknown; pdRenderTarget: { texture: unknown }; _renderPass(renderer: WebGLRenderer, material: unknown, target: null): void }
  // Each shape is drawn there from the sides it is drawn from in the picture: a sail from both, a wall of one side from its front only.
  own.normalMaterial.side = DoubleSide
  own.normalMaterial.onBeforeRender = (_renderer, _scene, _camera, _geometry, object: Object3D) => {
    const [first] = [(object as Mesh).material].flat()
    const side = first?.side ?? DoubleSide
    if (own.normalMaterial.side === side) return
    own.normalMaterial.side = side
    own.normalMaterial.needsUpdate = true
  }
  const laid = overlay()
  return {
    render() {
      // How deep a thing may be to shade what is beside it is in the world's units, so it goes by how far off the picture is seen from.
      pass.updateGtaoMaterial({ thickness: off() * DEEP })
      const hidden: { visible: boolean }[] = []
      scene.traverseVisible((o) => { if (unshaded(o)) hidden.push(o) })
      for (const o of hidden) o.visible = false
      try { pass.render(gl, null as never, null as never, 0, false) } finally { for (const o of hidden) o.visible = true }
      laid.uniforms.shade!.value = own.pdRenderTarget.texture
      laid.uniforms.depth!.value = own.depthTexture
      own._renderPass(gl, laid, null)
    },
    resize: (w, h) => pass.setSize(w * pixel(), h * pixel()),
    dispose: () => { laid.dispose(); pass.dispose() },
  }
}
