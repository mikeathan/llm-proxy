import { AdditiveBlending, Color, CylinderGeometry, DoubleSide, Group, Mesh, ShaderMaterial, SpotLight, Vector3 } from 'three'
import type { LabBeamOptions, LabSceneShares, LabStage } from '../../types/lab'
import type { LabPoint } from '../../types/lab/physics'
import { noisePicture } from '../looks/noise'
import { vec } from '../vec'

// A beam of light that is seen in the air (ADR-0202): fx.beam(stage, options), for a lighthouse, a searchlight, a headlight, a projector. The graphics card adds up what
// each ray meets on its way through the cone, so that it has no edge, and can be stood in. Rain, snow and dust make it stronger.

const LENGTH = 30
const ANGLE = 8
const WIDEST = 80
const LAMP = 0.012
const CLEAR = 0.4
const MURKY = 0.9
const LIGHTS = 5
const UP = new Vector3(0, 1, 0)

// The cone stands on its lamp along y, in the scene's units.
const VERTEX = `
varying vec3 at; varying vec3 eye; uniform float start; uniform float slope; uniform float reach;
void main() { at = position; eye = (inverse(modelMatrix) * vec4(cameraPosition, 1.0)).xyz; gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
  // Seen from inside, only its far side is there to be drawn: it must not go behind what stands in the light.
  if (eye.y > 0.0 && eye.y < reach && length(eye.xz) < start + slope * eye.y) gl_Position.z = -gl_Position.w * 0.9999; }`
const FRAGMENT = `
varying vec3 at; varying vec3 eye; uniform float start; uniform float slope; uniform float reach; uniform float power; uniform float dense; uniform float time; uniform vec3 tint; uniform sampler2D grain;
const int STEPS = 14;
// However deep one looks into it, what lies behind is still seen.
const float MOST = 0.62;
void main() {
  bool inside = eye.y > 0.0 && eye.y < reach && length(eye.xz) < start + slope * eye.y;
  if (inside == gl_FrontFacing) discard;
  vec3 ray = normalize(at - eye);
  // Where the ray is between the lamp and the end, and inside the round of the cone.
  float a = dot(ray.xz, ray.xz) - slope * slope * ray.y * ray.y, r0 = start + slope * eye.y, b = dot(eye.xz, ray.xz) - slope * ray.y * r0, c = dot(eye.xz, eye.xz) - r0 * r0;
  float flatRay = abs(ray.y) < 1e-5 ? 1e-5 : ray.y;
  float y0 = -eye.y / flatRay, y1 = (reach - eye.y) / flatRay;
  float near = max(0.0, min(y0, y1)), far = max(y0, y1), d = b * b - a * c;
  if (d > 0.0 && abs(a) > 1e-7) { float s = sqrt(d), t0 = min((-b - s) / a, (-b + s) / a), t1 = max((-b - s) / a, (-b + s) / a); if (a > 0.0) { near = max(near, t0); far = min(far, t1); } }
  if (far <= near) discard;
  float shake = fract(sin(dot(gl_FragCoord.xy, vec2(12.9898, 78.233))) * 43758.5453), pace = (far - near) / float(STEPS), sum = 0.0;
  for (int i = 0; i < STEPS; i++) {
    vec3 p = eye + ray * (near + (float(i) + shake) * pace);
    float wide = start + slope * max(0.0, p.y), off = length(p.xz) / wide, along = clamp(p.y / reach, 0.0, 1.0);
    float body = max(0.0, 1.0 - off * off); body *= body;
    float mist = 0.7 + 0.6 * texture2D(grain, p.xy / reach * 1.7 + vec2(time * 0.013, p.z / reach + time * 0.007)).r;
    // The light spreads out as the cone gets wider; the far end fades away.
    sum += body * mist / (wide * (0.35 + 2.2 * along)) * (1.0 - along * along);
  }
  // Seen against the light it is brighter: drops and dust throw most of it on.
  float against = 0.8 + 0.9 * pow(max(0.0, -ray.y), 4.0);
  gl_FragColor = vec4(tint * MOST * (1.0 - exp(-sum * pace * dense * power * against * 0.3)), 1.0);
  #include <colorspace_fragment>
}`

const sure = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) ? v : usual)

export function beam(stage: LabStage, given: LabBeamOptions = {}) {
  const options = given ?? {}
  const shares = stage.scene.userData as LabSceneShares
  const at = vec(options.at)
  const way = options.to ? vec(options.to).clone().sub(at) : vec(options.direction ?? [1, 0, 0]).clone()
  const reach = Math.max(1e-3, sure(options.length, options.to && way.lengthSq() ? way.length() : LENGTH))
  const slope = Math.tan((Math.max(0.2, Math.min(WIDEST, sure(options.angle, ANGLE))) * Math.PI) / 360)
  const start = Math.max(1e-4, sure(options.width, reach * LAMP))
  const group = new Group()
  group.position.copy(at)
  const tint = new Color(options.color ?? '#fff1cf')
  const uniforms = { start: { value: start }, slope: { value: slope }, reach: { value: reach }, power: { value: 1 }, dense: { value: CLEAR }, time: { value: 0 }, tint: { value: tint }, grain: { value: noisePicture() } }
  const shape = new CylinderGeometry(start + slope * reach, start, reach, 40, 1).translate(0, reach / 2, 0)
  const mesh = new Mesh(shape, new ShaderMaterial({ vertexShader: VERTEX, fragmentShader: FRAGMENT, uniforms, transparent: true, depthWrite: false, side: DoubleSide, blending: AdditiveBlending, toneMapped: false }))
  mesh.name = 'beam'
  mesh.userData = { backdrop: true, shadowed: true, low: () => {} }
  mesh.renderOrder = 2
  group.add(mesh)
  let lamp: SpotLight | null = null
  if (options.lights) {
    lamp = new SpotLight(tint, LIGHTS, reach, Math.min(Math.PI / 2.05, Math.atan(slope) * 1.1), 0.7, 0)
    lamp.userData.backdrop = lamp.target.userData.backdrop = true
    group.add(lamp, lamp.target)
  }
  stage.scene.add(group)

  const turned = new Vector3()
  /** Which way it points, before it turns by itself. */
  const point = () => {
    if (!way.lengthSq()) way.set(1, 0, 0)
    turned.copy(way).normalize()
    const { turns } = self
    if (turns) turned.applyAxisAngle(UP, (uniforms.time.value / turns) * 2 * Math.PI)
    mesh.quaternion.setFromUnitVectors(UP, turned)
    lamp?.target.position.copy(turned).multiplyScalar(reach)
  }
  const shine = () => {
    const power = Math.max(0, sure(self.power, 1))
    uniforms.power.value = power
    uniforms.dense.value = CLEAR + MURKY * (shares.murk ?? 0)
    mesh.visible = power > 0
    if (lamp) lamp.intensity = LIGHTS * power
  }
  const self = {
    /** To put on something that moves, such as the top of a tower or a car: group.add(beam.group). */
    group, mesh,
    power: sure(options.power, 1),
    turns: sure(options.turns, 0),
    /** Points it at a place. */
    aim(to: LabPoint) { way.copy(vec(to)).sub(group.getWorldPosition(new Vector3())); point() },
    /** Points it in a direction. */
    turn(direction: LabPoint) { vec(direction, way); point() },
  }
  point()
  shine()
  stage.onFrame((_dt, time) => {
    uniforms.time.value = time
    point()
    shine()
  })
  return self
}
