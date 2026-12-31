// The texts for the graphics card that draw a world, its air, its rings, a sun and the far stars (space.ts).

const FINISH = `
  #include <tonemapping_fragment>
  #include <colorspace_fragment>`

export const NOISE = `
float hash(vec3 p) { p = fract(p * vec3(0.1031, 0.1030, 0.0973)); p += dot(p, p.yxz + 33.33); return fract((p.x + p.y) * p.z); }
float soft(vec3 p) { vec3 i = floor(p), f = fract(p); f = f * f * (3.0 - 2.0 * f);
  return mix(mix(mix(hash(i), hash(i + vec3(1,0,0)), f.x), mix(hash(i + vec3(0,1,0)), hash(i + vec3(1,1,0)), f.x), f.y), mix(mix(hash(i + vec3(0,0,1)), hash(i + vec3(1,0,1)), f.x), mix(hash(i + vec3(0,1,1)), hash(i + vec3(1,1,1)), f.x), f.y), f.z); }
float layers(vec3 p) { float s = 0.0, a = 0.5; for (int i = 0; i < 7; i++) { s += a * soft(p); p = p * 2.03 + 17.1; a *= 0.5; } return s; }`

/** Worked out once for each world, as a picture of its ground all the way round (`part` 0), of its height and how rough it is (1), or of its clouds (2). */
export const BAKE_VERTEX = 'varying vec2 at; void main() { at = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }'
export const BAKE_FRAGMENT = `
uniform int ground; uniform int part; uniform vec3 c0; uniform vec3 c1; uniform vec3 c2; uniform vec3 c3; uniform vec3 storm; uniform float stormy; uniform float relief; uniform float craters; uniform float ice; uniform float bands; uniform float curls; uniform float clouds; uniform float seed; uniform sampler2D land; uniform float mapped;
varying vec2 at;${NOISE}
/** Middle and half size, in degrees: Sahara, Arabia, Persia and the Aral, Gobi and Tarim, Thar, Australia, Kalahari, the west of North America, Atacama and Patagonia. */
const vec4 DESERTS[9] = vec4[9](vec4(8.0, 23.0, 32.0, 10.0), vec4(47.0, 24.0, 14.0, 11.0), vec4(60.0, 37.0, 15.0, 11.0), vec4(92.0, 41.0, 24.0, 7.0), vec4(71.0, 27.0, 6.0, 5.0), vec4(131.0, -25.0, 17.0, 9.0), vec4(20.0, -24.0, 8.0, 7.0), vec4(-111.0, 33.0, 10.0, 10.0), vec4(-69.0, -30.0, 5.0, 20.0));
vec3 four(float k) { return k < 0.333 ? mix(c0, c1, k * 3.0) : k < 0.667 ? mix(c1, c2, k * 3.0 - 1.0) : mix(c2, c3, min(1.0, k * 3.0 - 2.0)); }
/** One crater to a cell, wholly inside it, so that no cell has to look at its neighbours. */
float pits(vec3 p, float many) { float h = 0.0, size = 5.0, deep = 1.0;
  for (int i = 0; i < 5; i++) { vec3 q = p * size + float(i) * 7.7 + seed, cell = floor(q); float r = 0.16 + 0.3 * hash(cell + 3.1);
    vec3 middle = 0.5 + (0.5 - r) * (vec3(hash(cell), hash(cell + 5.5), hash(cell + 9.2)) * 2.0 - 1.0);
    float d = length(fract(q) - middle) / r;
    if (hash(cell + 1.7) < 0.55 * many && d < 1.0) h += deep * (d < 0.72 ? -0.75 + 2.0 * d * d : 0.287 * smoothstep(1.0, 0.72, d));
    size *= 1.9; deep *= 0.62; }
  return h; }
void main() {
  float round = at.x * 6.2831853, down = (1.0 - at.y) * 3.14159265;
  vec3 p = vec3(-cos(round) * sin(down), cos(down), sin(round) * sin(down)), s = p + seed * 3.7;
  float lat = abs(p.y);
  vec3 colour = vec3(0.0); float high = 0.5, rough = 0.95;
  if (part == 2) {
    vec3 q = s * vec3(2.2, 3.6, 2.2); q += 1.6 * vec3(layers(q + 3.0), layers(q + 9.0), layers(q + 15.0)) - 0.8;
    float k = layers(q) + 0.12 * sin(p.y * 12.0);
    gl_FragColor = vec4(vec3(smoothstep(0.78 - clouds * 0.42, 1.0 - clouds * 0.36, k) * 0.95), 1.0); return;
  }
  if (ground == 1) {
    // Bands that run round it, drawn out and curled where two of them meet; a storm turns what is round it.
    vec3 q = p; float eye = 0.0;
    if (stormy > 0.5) { float a = atan(p.z, p.x) - 0.9; a = atan(sin(a), cos(a)); vec2 off = vec2(a * 0.9, asin(clamp(p.y, -1.0, 1.0)) + 0.38) / vec2(0.24, 0.115); float far = length(off); eye = smoothstep(1.25, 0.55, far); q.y += 0.05 * off.y * exp(-far * far * 0.4) * -1.0; }
    float curl = (layers(vec3(s.x * 3.0, s.y * 9.0, s.z * 3.0)) - 0.5) * 0.10 * curls + (layers(vec3(s.x * 9.0, s.y * 30.0, s.z * 9.0)) - 0.5) * 0.035 * curls;
    float y = (q.y + curl) * bands;
    float k = 0.55 * soft(vec3(y * 1.3 + seed, 0.5, 0.5)) + 0.3 * soft(vec3(y * 3.1 + 4.0, 7.5, seed)) + 0.15 * soft(vec3(y * 9.0, 2.5, 1.5));
    k = clamp((k - 0.5) * 2.9 + 0.5 + (layers(vec3(s.x * 6.0, s.y * 40.0, s.z * 6.0)) - 0.5) * 0.3 * min(1.0, curls), 0.0, 1.0);
    colour = mix(four(k), storm * (0.85 + 0.3 * layers(s * 14.0)), eye * 0.85) * (1.0 - 0.25 * lat * lat);
  } else if (ground == 2 || ground == 3) {
    vec2 place = at + (vec2(layers(s * 24.0), layers(s * 24.0 + 5.0)) - 0.5) * vec2(0.008, 0.012);
    float hills = layers(s * 5.0), fine = layers(s * 16.0);
    float shore = mapped > 0.5 && ground == 2 ? smoothstep(0.35, 0.65, texture2D(land, place).r) : smoothstep(0.545, 0.56, layers(s * 1.7) + (fine - 0.5) * 0.06);
    float wet = layers(s * 3.0 + 4.0) + (fine - 0.5) * 0.35;
    float lon = at.x * 360.0 - 180.0, north = at.y * 180.0 - 90.0;
    // Green round the middle and in the north, sand where the air comes down dry: on the Earth in its own deserts.
    float dry = 0.0;
    if (ground == 2 && mapped > 0.5) { for (int i = 0; i < 9; i++) { vec4 e = DESERTS[i]; dry = max(dry, 1.0 - length((vec2(lon, north) - e.xy) / e.zw)); } dry = smoothstep(-0.12, 0.3, dry + (wet - 0.6) * 0.9); }
    else dry = smoothstep(0.12, 0.27, lat) * smoothstep(0.62, 0.45, lat) * smoothstep(0.42, 0.62, wet + 0.1);
    vec3 grown = mix(c2 * (0.75 + 0.5 * fine), c3, clamp(dry * 1.2, 0.0, 1.0));
    grown = mix(grown, vec3(0.16, 0.15, 0.09), smoothstep(0.75, 0.93, lat) * 0.7);
    grown *= 0.7 + 0.6 * hills;
    vec3 sea = mix(c0, c1, smoothstep(0.4, 0.75, layers(s * 2.6)));
    float sheet = ground == 2 && mapped > 0.5 ? smoothstep(1.05, 0.85, length(vec2((lon + 41.0) / 17.0, (north - 72.0) / 12.0))) * shore : 0.0;
    float cold = lat + (fine - 0.5) * 0.12 + (p.y < 0.0 ? 0.03 : 0.0) + shore * 0.02;
    float frost = max(sheet, smoothstep(1.06 - ice * 0.2, 1.075 - ice * 0.2, cold));
    colour = mix(mix(sea, grown, shore), vec3(0.88, 0.92, 0.96), frost);
    high = shore * (0.25 + 0.75 * hills) * relief; rough = mix(mix(0.38, 0.95, shore), 0.7, frost);
  } else {
    float broad = layers(s * 1.6), fine = layers(s * 9.0), dug = pits(p, craters);
    float ridge = 1.0 - abs(2.0 * layers(s * 3.4 + 2.0) - 1.0);
    high = 0.5 + relief * ((broad - 0.5) * 0.5 + (fine - 0.5) * 0.35 + dug * 0.22);
    float k = clamp((broad - 0.5) * 1.9 + 0.5 + (fine - 0.5) * 0.6 + dug * 0.18, 0.0, 1.0);
    if (ground == 4) {
      float crack = smoothstep(0.86, 0.985, ridge + (fine - 0.5) * 0.14) + smoothstep(0.36, 0.24, broad);
      crack = clamp(crack, 0.0, 1.0); colour = mix(mix(c0, c1, k), mix(c2, c3, crack * crack) , crack); high -= crack * 0.2; rough = crack;
      if (part == 1) { gl_FragColor = vec4(clamp(high, 0.0, 1.0), 0.9, crack, 1.0); return; }
    } else colour = four(k);
    if (ice > 0.0) colour = mix(colour, vec3(0.9, 0.93, 0.96), smoothstep(1.02 - ice * 0.3, 1.05 - ice * 0.3, lat + (fine - 0.5) * 0.14));
  }
  gl_FragColor = part == 1 ? vec4(clamp(high, 0.0, 1.0), rough, 0.0, 1.0) : vec4(colour, 1.0);
}`

/** `lamp` is what lights it: a place (w 1) or a direction (w 0). */
export const AIR_VERTEX = 'varying vec3 place; void main() { vec4 w = modelMatrix * vec4(position, 1.0); place = w.xyz; gl_Position = projectionMatrix * viewMatrix * w; }'
/** By how near the middle of the world a ray passes: brightest at its edge, thin over it and gone at the top of the air. */
export const AIR_FRAGMENT = `
uniform vec3 tint; uniform vec4 lamp; uniform vec3 middle; uniform float radius; uniform float top; varying vec3 place;
void main() {
  vec3 ray = normalize(place - cameraPosition), to = middle - cameraPosition; float along = dot(to, ray);
  vec3 near = cameraPosition + ray * along - middle; float b = length(near) / radius;
  vec3 face = b < 1.0 ? near / radius - ray * sqrt(1.0 - b * b) : near / (b * radius);
  float light = smoothstep(-0.28, 0.45, dot(face, normalize(lamp.xyz - middle * lamp.w)));
  float glow = b < 1.0 ? 0.1 + 0.9 * pow(b, 7.0) : pow(max(0.0, (top - b) / (top - 1.0)), 2.2);
  gl_FragColor = vec4(tint * glow * light * 0.9, 1.0);
  #include <colorspace_fragment>
}`

export const RING_VERTEX = 'varying vec3 place; varying vec2 flat2; void main() { flat2 = position.xz; vec4 w = modelMatrix * vec4(position, 1.0); place = w.xyz; gl_Position = projectionMatrix * viewMatrix * w; }'
export const RING_FRAGMENT = `
uniform vec3 tint; uniform vec4 lamp; uniform vec3 middle; uniform vec3 axis; uniform float radius; uniform float from; uniform float to; uniform float thin; varying vec3 place; varying vec2 flat2;${NOISE}
void main() {
  float r = length(flat2);
  float grain = 0.6 * soft(vec3(r * 70.0, 0.5, 0.5)) + 0.4 * soft(vec3(r * 260.0, 3.5, 0.5));
  float edge = smoothstep(from, from + 0.02, r) * smoothstep(to, to - 0.01, r);
  // Saturn's: a faint inner one, a bright one, a gap, and an outer one with a hair's gap of its own.
  float thick = r < 1.525 ? 0.16 + 0.3 * smoothstep(1.24, 1.525, r) * grain : r < 1.95 ? 0.72 + 0.28 * grain : r < 2.03 ? 0.05 : 0.5 + 0.22 * grain;
  if (abs(r - 2.214) < 0.006) thick *= 0.15;
  if (thin > 0.5) thick = pow(soft(vec3(r * 45.0, 1.5, 0.5)), 7.0) * 1.6 + smoothstep(0.05, 0.0, abs(r - to + 0.04)) * 0.5;
  vec3 light = normalize(lamp.xyz - place * lamp.w), off = place - middle; float along = dot(off, light);
  float shade = along < 0.0 ? smoothstep(radius * 0.97, radius * 1.03, length(off - light * along)) : 1.0;
  // From the side the light does not fall on it shines through, less.
  float side = dot(axis, light) * dot(axis, cameraPosition - place) > 0.0 ? 1.0 : 0.45;
  gl_FragColor = vec4(tint * (0.55 + 0.6 * grain) * (0.03 + 1.15 * shade * side), clamp(thick * edge, 0.0, 1.0));${FINISH}
}`

export const SUN_VERTEX = 'varying vec3 on; varying vec3 face; varying vec3 view; void main() { on = normalize(position); face = normalize(normalMatrix * normal); vec4 at = modelViewMatrix * vec4(position, 1.0); view = -at.xyz; gl_Position = projectionMatrix * at; }'
export const SUN_FRAGMENT = `
uniform vec3 tint; uniform float time; varying vec3 on; varying vec3 face; varying vec3 view;${NOISE}
void main() {
  vec3 p = on * 7.0 + vec3(0.0, time * 0.04, 0.0);
  float boil = layers(p + 1.8 * layers(p * 1.3 + time * 0.05)), fine = soft(on * 42.0 + time * 0.12), spot = smoothstep(0.27, 0.36, layers(on * 2.3 + 11.0));
  float edge = max(0.0, dot(normalize(face), normalize(view)));
  vec3 colour = mix(tint * vec3(1.0, 0.42, 0.12), tint * vec3(1.0, 0.84, 0.5), smoothstep(0.34, 0.74, boil * 0.85 + fine * 0.16)) * mix(0.45, 1.0, spot);
  gl_FragColor = vec4(colour * (0.4 + 0.75 * pow(edge, 0.6)) * 1.15, 1.0);${FINISH}
}`
/** The light round a sun, always turned to the one who looks. */
export const HALO_VERTEX = 'uniform float wide; varying vec2 off; void main() { off = position.xy * 2.0; vec4 at = modelViewMatrix * vec4(0.0, 0.0, 0.0, 1.0); at.xy += position.xy * wide * length(modelMatrix[0].xyz); gl_Position = projectionMatrix * at; }'
export const HALO_FRAGMENT = `
uniform vec3 tint; uniform float inner; varying vec2 off;
void main() { float r = length(off); if (r > 1.0) discard; float past = max(0.0, r - inner) / (1.0 - inner);
  gl_FragColor = vec4(tint * (0.62 * exp(-past * 11.0) + 0.07 * exp(-past * 3.0)) * smoothstep(1.0, 0.6, r), 1.0);
  #include <colorspace_fragment>
}`

export const STAR_VERTEX = `
attribute vec4 look; uniform float ratio; varying vec3 tint; varying float bright;
void main() { tint = look.rgb; bright = look.a; vec4 at = projectionMatrix * vec4(mat3(viewMatrix) * position, 1.0); gl_Position = at.xyww; gl_PointSize = ratio * (1.0 + 2.4 * bright * bright); }`
export const STAR_FRAGMENT = `
varying vec3 tint; varying float bright;
void main() { float r = length(gl_PointCoord * 2.0 - 1.0); gl_FragColor = vec4(tint * (0.25 + 1.1 * bright) * smoothstep(1.0, 0.25, r), 1.0);
  #include <colorspace_fragment>
}`
export const FAR_VERTEX = 'varying vec3 way; void main() { way = position; vec4 at = projectionMatrix * vec4(mat3(viewMatrix) * position, 1.0); gl_Position = at.xyww; }'
export const FAR_FRAGMENT = `
uniform sampler2D band; uniform float strong; varying vec3 way;
void main() { vec3 d = normalize(way); vec2 at = vec2(atan(d.z, -d.x) / 6.2831853, 1.0 - acos(clamp(d.y, -1.0, 1.0)) / 3.14159265);
  gl_FragColor = vec4(textureLod(band, at, 0.0).rgb * strong, 1.0);
  #include <colorspace_fragment>
}`
/** The Milky Way as a picture all round: a band of light with dust before it, brightest to one side. */
export const BAND_FRAGMENT = `
varying vec2 at;${NOISE}
void main() {
  float round = at.x * 6.2831853, down = (1.0 - at.y) * 3.14159265;
  vec3 p = vec3(-cos(round) * sin(down), cos(down), sin(round) * sin(down)), pole = normalize(vec3(0.42, 0.72, 0.55)), heart = normalize(cross(pole, vec3(0.2, 0.3, 1.0)));
  float off = dot(p, pole) + (layers(p * 3.0) - 0.5) * 0.16, core = pow(max(0.0, dot(p, heart)), 3.0);
  float glow = exp(-off * off / (0.012 + 0.02 * core)) * (0.25 + 0.65 * layers(p * 6.0)) * (0.3 + 0.5 * core);
  float dust = smoothstep(0.42, 0.66, layers(p * 5.0 + 21.0)) * exp(-off * off / 0.006);
  gl_FragColor = vec4(mix(vec3(0.36, 0.44, 0.66), vec3(0.85, 0.7, 0.55), core) * glow * (1.0 - 0.8 * dust), 1.0);
}`

/** Craters on a world (lab/space/impacts.ts): a dark floor, a bright rim, what was thrown out round it, and a glow while it is new. */
export const IMPACT_VERTEX = 'varying vec3 vStruck;'
export const IMPACT_PARS = `uniform vec4 impacts[8]; uniform float impactHeat[8]; uniform int impactCount; varying vec3 vStruck;
float struckAt(int i) { return impacts[i].w > 0.0 ? acos(clamp(dot(normalize(vStruck), impacts[i].xyz), -1.0, 1.0)) / impacts[i].w : 9.0; }`
export const IMPACT_COLOUR = `for (int i = 0; i < 8; i++) {
  if (i >= impactCount) break;
  float d = struckAt(i);
  if (d > 2.6) continue;
  vec3 ray = normalize(vStruck) - impacts[i].xyz;
  float torn = 0.6 + 0.4 * sin(atan(ray.y + ray.x * 0.3, ray.z - ray.x * 0.2) * 14.0 + impacts[i].x * 40.0);
  diffuseColor.rgb = mix(diffuseColor.rgb, vec3(0.05, 0.035, 0.025), 0.85 * (1.0 - smoothstep(0.55, 1.0, d)));
  diffuseColor.rgb += vec3(0.3, 0.25, 0.2) * (exp(-49.0 * (d - 1.05) * (d - 1.05)) + 0.5 * torn * smoothstep(1.0, 1.25, d) * (1.0 - smoothstep(1.3, 2.6, d)));
}`
export const IMPACT_GLOW = 'for (int i = 0; i < 8; i++) if (i < impactCount) totalEmissiveRadiance += vec3(3.0, 1.1, 0.25) * impactHeat[i] * (1.0 - smoothstep(0.2, 1.2, struckAt(i)));'
