import { HalfFloatType, type PerspectiveCamera, type Scene as ThreeScene, Vector2, WebGLRenderTarget, type WebGLRenderer } from 'three'
import { type Pass } from 'three/examples/jsm/postprocessing/Pass.js'
import { EffectComposer } from 'three/examples/jsm/postprocessing/EffectComposer.js'
import { GTAOPass } from 'three/examples/jsm/postprocessing/GTAOPass.js'
import { OutputPass } from 'three/examples/jsm/postprocessing/OutputPass.js'
import { ShaderPass } from 'three/examples/jsm/postprocessing/ShaderPass.js'
import { RenderPass } from 'three/examples/jsm/postprocessing/RenderPass.js'
import { UnrealBloomPass } from 'three/examples/jsm/postprocessing/UnrealBloomPass.js'
import type { Scene, SceneEffects, SceneObject, SceneRig } from '../../types/canvas'

// Bloom and ambient occlusion (ADR-0129), only where a frame is worth the cost: the still picture and the expanded view, never an inline live view, which
// shares a few WebGL contexts on a phone. Both run in three.js's own composer; nothing is fetched. One rig is made for a world and a size and freed with it.


const BLOOM = { strength: 0.6, radius: 0.5, threshold: 1 } as const

const hasGlow = (list: readonly SceneObject[]): boolean => list.some((o) => o.material === 'glow' || hasGlow(o.children ?? []))

/** The effects a scene asks for by what it holds. Occlusion is a full extra pass over the depth, fine once for a still but too slow for every frame of a turning view (software GL stalled the page), so only a still takes it. */
export const effectsOf = (scene: Scene, still: boolean): SceneEffects => ({ bloom: scene.background !== null && hasGlow(scene.objects), occlusion: still })


// Bloom blurs the picture, so one pixel that is not a number, which a shader's pow() of a slightly negative value gives, turns all of it black (a Lab scene,
// 2026-12-25). Such a pixel is drawn black by itself instead. A few pixels of an enormous brightness are spread by the blur into a ball of light (broken water
// in the Lab, 2026-12-28), so what goes into it is held to what still glows like a light.
const ONLY_NUMBERS = {
  name: 'OnlyNumbers',
  uniforms: { tDiffuse: { value: null } },
  vertexShader: 'varying vec2 at; void main() { at = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }',
  fragmentShader: `uniform sampler2D tDiffuse; varying vec2 at;
void main() { vec4 c = texture2D(tDiffuse, at); bool bad = any(isnan(c)) || any(isinf(c)); gl_FragColor = bad ? vec4(0.0, 0.0, 0.0, 1.0) : clamp(c, 0.0, 6.0); }`,
}

/** Three's high pass takes every surface brighter than its threshold for a light. A white one in full sun passes it, and whole snowfields washed out into a haze
 * (2026-12-29). This asks more of a surface the less colour it has; what glows in colour, such as lava, is as it was. */
const LUMA = 'float v = luminance( texel.xyz );'
export function paleHighPass(fragment: string, pale: number): string {
  if (!fragment.includes(LUMA)) throw new Error('the high pass of the glow is written another way')
  return fragment.replace(LUMA, `${LUMA}
\t\t\tfloat hi = max( texel.r, max( texel.g, texel.b ) );
\t\t\tfloat grey = 1.0 - clamp( ( hi - min( texel.r, min( texel.g, texel.b ) ) ) / max( hi, 0.001 ) * 2.0, 0.0, 1.0 );
\t\t\tv -= grey * max( 0.0, ${pale.toFixed(3)} - luminosityThreshold );`)
}

const SAMPLES = 4

/** Makes the rig, or null when no effect is wanted or the passes cannot be made (the caller then draws plainly). Its targets are multisampled, so the edges stay as smooth as the plain renderer's. */
export function makeRig(gl: WebGLRenderer, world: ThreeScene, camera: PerspectiveCamera, effects: SceneEffects, width: number, height: number): SceneRig | null {
  if (!effects.bloom && !effects.occlusion) return null
  // A composer frees only its own targets, so every pass added is kept here and freed with it.
  const passes: Pass[] = []
  let composer: EffectComposer | null = null
  const free = () => {
    for (const pass of passes) pass.dispose()
    composer?.dispose()
  }
  try {
    const pixel = gl.getPixelRatio()
    const target = new WebGLRenderTarget(width * pixel, height * pixel, { type: HalfFloatType, samples: SAMPLES })
    composer = new EffectComposer(gl, target)
    composer.setSize(width, height)
    passes.push(new RenderPass(world, camera))
    if (effects.occlusion) passes.push(new GTAOPass(world, camera, width, height))
    if (effects.bloom) {
      const bloom = new UnrealBloomPass(new Vector2(width, height), BLOOM.strength, BLOOM.radius, BLOOM.threshold)
      if (effects.pale) bloom.materialHighPassFilter.fragmentShader = paleHighPass(bloom.materialHighPassFilter.fragmentShader, effects.pale)
      passes.push(new ShaderPass(ONLY_NUMBERS), bloom)
    }
    passes.push(new OutputPass())
    for (const pass of passes) composer.addPass(pass)
    const made = composer
    return { render: () => made.render(), resize: (w, h) => {
      // Its targets are resized and none of its shaders made again, which would hold the picture up.
      made.setPixelRatio(gl.getPixelRatio())
      made.setSize(w, h)
    }, dispose: free }
  } catch {
    free()
    return null
  }
}
