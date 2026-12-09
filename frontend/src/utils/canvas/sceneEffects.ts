import { type PerspectiveCamera, type Scene as ThreeScene, Vector2, type WebGLRenderer } from 'three'
import { EffectComposer } from 'three/examples/jsm/postprocessing/EffectComposer.js'
import { GTAOPass } from 'three/examples/jsm/postprocessing/GTAOPass.js'
import { OutputPass } from 'three/examples/jsm/postprocessing/OutputPass.js'
import { RenderPass } from 'three/examples/jsm/postprocessing/RenderPass.js'
import { UnrealBloomPass } from 'three/examples/jsm/postprocessing/UnrealBloomPass.js'
import type { Scene, SceneEffects, SceneObject, SceneRig } from '../../types/canvas'

// Bloom and ambient occlusion (ADR-0129), only where a frame is worth the cost: the still picture and the expanded view, never an inline live view, which
// shares a few WebGL contexts on a phone. Both run in three.js's own composer; nothing is fetched. One rig is made for a world and a size and freed with it.


const BLOOM = { strength: 0.7, radius: 0.5, threshold: 1 } as const

const hasGlow = (list: readonly SceneObject[]): boolean => list.some((o) => o.material === 'glow' || hasGlow(o.children ?? []))

/** The effects a scene asks for by what it holds. Occlusion is a full extra pass over the depth, fine once for a still but too slow for every frame of a turning view (software GL stalled the page), so only a still takes it. */
export const effectsOf = (scene: Scene, still: boolean): SceneEffects => ({ bloom: scene.background !== null && hasGlow(scene.objects), occlusion: still })


/** Makes the rig, or null where the effects cannot be made (a renderer without what the passes need): the caller draws plainly then. */
export function makeRig(gl: WebGLRenderer, world: ThreeScene, camera: PerspectiveCamera, effects: SceneEffects, width: number, height: number): SceneRig | null {
  try {
    const composer = new EffectComposer(gl)
    composer.setSize(width, height)
    composer.addPass(new RenderPass(world, camera))
    if (effects.occlusion) composer.addPass(new GTAOPass(world, camera, width, height))
    if (effects.bloom) composer.addPass(new UnrealBloomPass(new Vector2(width, height), BLOOM.strength, BLOOM.radius, BLOOM.threshold))
    composer.addPass(new OutputPass())
    return { render: () => composer.render(), dispose: () => composer.dispose() }
  } catch {
    return null
  }
}
