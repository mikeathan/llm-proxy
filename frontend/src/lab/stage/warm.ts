import { Light, type Object3D, PointLight, type Scene, SpotLight } from 'three'

// What a page keeps hidden until something happens (a fireball, a crater, a flash) was made ready by the graphics card in the very picture it first showed in,
// which stood still for it. It is drawn once, unseen, before the opening instead.

/** Shows all that is hidden and could be drawn, and gives back how to hide it again; null when there is nothing. The lights that are counted steadily (lights.ts) are shown too; what holds any other stays hidden, as it would change how everything else is drawn. */
export function showHidden(scene: Scene): (() => void) | null {
  const hidden: Object3D[] = []
  const culled: Object3D[] = []
  const lit = (o: Object3D) => { let any = false; o.traverse((c) => { any ||= c instanceof Light && !(c instanceof PointLight || c instanceof SpotLight) }); return any }
  const visit = (o: Object3D, under: boolean) => {
    if (o.userData.standsIn) return
    const own = !o.visible
    if (own && lit(o)) return
    if (own) { o.visible = true; hidden.push(o) }
    // Out of the camera's sight it would not be drawn either.
    if ((own || under) && o.frustumCulled) { o.frustumCulled = false; culled.push(o) }
    for (const child of o.children) visit(child, own || under)
  }
  for (const child of scene.children) visit(child, false)
  if (!hidden.length) return null
  return () => {
    for (const o of hidden) o.visible = false
    for (const o of culled) o.frustumCulled = true
  }
}
