import { type Light, type Object3D, PointLight, type Scene, SpotLight } from 'three'

// The renderer makes every material of a scene anew when the number of its lights changes. A meteor that was hidden with the light inside it held the picture up
// for 0.3 seconds. So for each light that goes, one that gives no light takes its place, and those that wait to be seen are counted from the start.

/** Counts them before every picture of the scene, also one that a part of the library takes for itself in the middle of a step (weather.ts). */
export function steadyLights(scene: Scene): () => void {
  const kinds = [
    { is: (o: Object3D) => o instanceof PointLight, make: () => new PointLight(0, 0), most: 0, spare: [] as Object3D[] },
    { is: (o: Object3D) => o instanceof SpotLight, make: () => new SpotLight(0, 0), most: 0, spare: [] as Object3D[] },
  ]
  const count = () => {
    const [all, seen] = [[0, 0], [0, 0]]
    const visit = (o: Object3D, shown: boolean) => {
      const visible = shown && o.visible
      const k = (o as Light).isLight ? kinds.findIndex((kind) => kind.is(o)) : -1
      if (k >= 0 && !o.userData.standsIn) {
        all[k]!++
        if (visible) seen[k]!++
      }
      for (const child of o.children) visit(child, visible)
    }
    visit(scene, true)
    kinds.forEach((kind, k) => {
      kind.most = Math.max(kind.most, all[k]!)
      const lack = kind.most - seen[k]!
      while (kind.spare.length < lack) {
        const light = kind.make()
        light.userData = { standsIn: true, backdrop: true }
        kind.spare.push(light)
        scene.add(light)
      }
      kind.spare.forEach((light, i) => { light.visible = i < lack })
    })
  }
  const before = scene.onBeforeRender
  scene.onBeforeRender = function (...drawn) {
    before.apply(this, drawn)
    count()
  }
  return count
}
