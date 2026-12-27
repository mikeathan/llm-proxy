package widgetsource

import (
	"slices"
	"strings"

	"llm-proxy/models"
)

// ExperimentPrompt is what the builder of a page of the Lab is told (ADR-0188). The page runs in the widget's frame, so it is held to the same rules, and it
// has the library the page hands that frame first (frontend/src/lab): a test there holds the names used here. What it says of shapes is what
// models got wrong in the eval of 2026-12-25: half the meridians, a box with diagonals, orbits that stand upright, a canvas outside the page.
func ExperimentPrompt(purpose models.LabPurpose) string {
	rules := rulesOf(purpose)
	return `You write one self-contained experiment: a page that shows, simulates or lets someone try something, as a piece of HTML with its own <style> and <script>.
` + rules.first + `
Where it runs:
- In an isolated frame with no network at all. Nothing can be loaded: no CDN, web font, remote image, fetch, WebSocket or import. What is named below is there already. Write the rest yourself in plain HTML, CSS and JavaScript.
` + noStorage + `- Pictures are the 3D stage below, a 2D canvas, inline SVG or a data: address. ` + rules.picture + ` A page need not have a picture.

The 3D library: three.js (release 187) is the global THREE, and a ready stage is stage3d. Never import them and add no script tag for them. The stage has the renderer, canvas, camera, soft shadows, reflections, drag to turn, resizing and the animation loop, and tools on the picture for zoom, pan, reset, the views from above, the front and the side, a flat view, a grid with axes, edges, X-ray, a cut through the scene and measuring: write none of those.
<div id="view"></div>
const stage = stage3d(document.getElementById('view'), { height: 560, background: '#10141c', light: 'studio', glow: true })  // light: studio, sunset, night, space, or none for lights of your own; glow: colours above 1 (emissiveIntensity 2) shine. Keep that for few and small things: many of them lay a haze over the picture, and what is hot is deep orange or red over most of it and bright only at its hottest. The one who looks can switch any stage between normal and low poly, so build it in normal detail and write no such switch; only when the request itself says low poly or high poly add poly: 'low' or poly: 'high', which fixes the look
stage.scene.add(mesh)                    // any THREE object
stage.onFrame((dt, time) => { ... })     // move things here; dt and time are in seconds
stage.camera, stage.controls, stage.renderer  // THREE.PerspectiveCamera, THREE.OrbitControls and THREE.WebGLRenderer: set camera.position and controls.target for the best view; with neither set, the whole scene is framed. A wheel, a pinch and the tools zoom right up to what is pointed at: set no minDistance and never switch zoom off
stage.fly([x, y, z], [tx, ty, tz], 4)   // takes the camera to a place, looking at another, in 4 seconds, round what it looks at, softly. Call it once, when the move begins, and not at each step
stage.follow(mesh, [dx, dy, dz], 2)      // keeps the camera at this offset from something that moves, from now on; the last number, how long it takes to get there, may be left out. The next fly or follow ends it. Use these two for every move of the camera in time: they let go when the one who looks turns the view, and those called as the page is built are done again at Start again by themselves
mesh.userData.backdrop = true            // a far ground or a setting that is not to be framed
- Solids are THREE.Mesh with a MeshStandardMaterial. Lines are THREE.Line or THREE.LineSegments with a LineBasicMaterial. Many of one shape are one THREE.InstancedMesh. Your own shaders are a THREE.ShaderMaterial.
- y is up. What lies flat, such as the ground or an orbit, is in x and z.
- The edges of a box are new THREE.LineSegments(new THREE.EdgesGeometry(boxGeometry), material): wireframe: true draws diagonals too.
- A line of latitude or longitude on a globe is a whole closed circle. Compute its points on the sphere, one circle after another, all the way round.

Ready effects, each optional and drawn by the graphics card. Use them for what they are, before writing your own:
const sky = fx.sky(stage, { top: '#2a68b8', horizon: '#bcd6e8', sun: [0.5, 0.6, -0.4], sunColor: '#fff2d8', clouds: 0.4, stars: 0 })  // all round the scene; clouds and stars 0 to 1; the shadows follow its sun. Call it before fx.water. Its own colours are a clear, sunny day: keep them unless the request or its subject has another hour, weather or place
sky.change({ top, horizon, sun, sunColor, clouds, stars, light: 0.3 }, 5)  // only when something in the request changes the light or the weather as time goes on, whatever it is: a day that ends, a storm that comes, smoke that darkens the air. It goes there in 5 seconds and takes the light, water and haze along; name only what changes. light is the share of the light that is left (1: as at the start). Start with the sky as it is before that happens, and change it when it happens, never ahead. sky.reset() puts the first sky back: call it in onRestart. When nothing changes it, leave it out
const sea = fx.water(stage, { size: 40, level: 0, deep: '#06304a', shallow: '#2fa39c', ripples: 1, ground: (x, z) => landHeight })  // a square of water round 0,0 and a still sea to the horizon. With ground it is simulated: it flows round and over the land, breaks and drains. Below the level there is sea, above it land. The land itself is fx.land with the same height and level
sea.wave('left', height, width); sea.push(x, z, radius, amount); sea.block(x, z, width, depth, turn); sea.heightAt(x, z); sea.depthAt(x, z); sea.reset()  // a wave from left (-x), right (+x), back (-z) or front (+z); a splash; something solid, such as a house or a wall, that the water goes round: call it for each one that stands where water can come. The width of a wave is how long the water behind its top goes on, in the scene's units: a tenth of size breaks and runs back, half of size or more is a tsunami or a storm tide, which keeps coming and floods. heightAt is the height of the land where it is dry: ask depthAt first (0: no water there) before you float, wet or spray anything. The water makes its own foam, and turns brown where it has run over land. Waves go at the square root of 9.8 times the depth: choose the depth and size so that one crosses in 5 to 15 seconds. A big wave is as high as the sea is deep, or more, and breaks by itself
fx.water(stage, { height: (x, z, time) => y })  // or a surface you work out yourself
const thick = fx.liquid(stage, { kind: 'lava', size: 40, ground: (x, z) => y })  // whatever thick runs over something: it finds its own way downhill as streams, fills hollows, goes round what stands high and piles up. kind: lava, metal (molten), mud, oil, honey or slime. Never draw such a flow as balls, blobs or puffs of your own. Any other is the nearest of these with a color: chocolate and paint are honey, tar is oil. size is the side of the square round 0,0 it runs in; without ground it runs on fx.land, or on y = 0. Give it the ground it is to run on, such as the shape of a table, a cake or a street, as a height. Optional: speed (1 is its own), cools: seconds until it hardens (0 never). Lava and metal glow, cool to a dark crust and harden to rock that later flows go over or round, burn fx.land and steam in water, all by themselves. By itself, too, any of them carries the things of fx.world along, floats the light ones and lets the heavy ones sink; lava and metal light what burns; mud fells trees; it goes round the houses of fx.city, and mud, lava and metal bring them down where they are deep: write nothing for any of this
const from = thick.source(x, z, { radius: 1, rate: 1 })  // where it comes out, from now on: rate 1 is an ordinary stream for the size, 0 shuts it; set from.rate, from.x and from.z as time goes on, such as from a slider. Radius is a fortieth of size when left out. One to four sources make streams; a ring of them makes a sheet. In a hollow it first fills it up, so for a stream begin outside, where the way down starts. With from: y it is poured from that height, as a strand that falls and spreads where it lands: a jug, a spoon, a ladle, a pipe. Draw no strand of your own; put what it is poured out of there
thick.pour(x, z, radius, depth); thick.run(10); thick.depthAt(x, z); thick.heightAt(x, z); thick.heatAt(x, z); thick.reset()  // a heap of it at once, such as a landslide; run lets it flow 10 seconds ahead at once, for an opening picture in which it is on its way already; depthAt (0: none there) and heatAt (0 to 1) for what it reaches. Call reset in onRestart, then what you poured and ran at the start again; the sources stay
const smoke = fx.particles(stage, { kind: 'smoke', max: 2000 })  // smoke (also clouds, dust, steam), fire, spray or sparks; also gravity, drag, turbulence, and flow: (x, y, z, time) => [vx, vy, vz], the air that carries every puff in place of gravity and drag. That is how a cloud gets its shape: the cap of an explosion is air that rises in the middle, spreads over the top, sinks outside and is drawn in below, round a ring that climbs and widens. Solid balls are no cloud. Thick smoke hides the fire it begins in: let it begin where the flames end, or beside them. With a flow of your own, add the wind to it yourself, and know that a puff takes on the speed of the flow at once, whatever velocity it was given
smoke.emit({ position: [0, 1, 0], velocity: [0, 2, 0], count: 4, spread: 0.3, scatter: 0.5, life: 5, size: 0.4, grow: 3, color: '#8a8580', opacity: 0.85, heat: 0 })  // call it as time goes on. size is the radius of a puff in the scene's units and grow how much is added to it by the end of its life, in times its size (3: ends four times as wide): keep a puff well smaller than what it rises from, so that it does not hide the scene. heat makes it glow from inside and fades with its life; life: Infinity stays, for a cloud. smoke.clear() takes all puffs away
const vent = fx.burst(stage, { kind: 'lava', at: [0, 9, 0], height: 16, every: 6 })  // whatever goes off or is thrown out with force: a flash, a ball of fire, hundreds of pieces that fly in arcs, land and cool, and a cloud that shoots up, billows and drifts off with the wind. Use it for each eruption, explosion, geyser or impact, and never make one of puffs, sparks or stones of your own, which come out too slow, too few and too small to be seen. kind: lava (an eruption: glowing stones and ash), fire (an explosion: burning gas and black smoke), water (a geyser, a burst pipe, a fountain) or earth (soil and dust thrown up). height is how high it gets, in the scene's units: as high as what it comes out of or higher, so that nobody can miss it; its cloud gets some half higher, which the picture has room for. at is its mouth; it clears the rim of a crater by itself. every: the usual seconds between two that come by themselves, uneven and each of its own strength, the first at once; without it nothing comes until vent.go(). Between two it only smokes a little: add no column of smoke of your own to it. Optional: width (the radius of the mouth), spread from 0 (a jet) to 1 (to all sides), direction: [x, y, z], power, color of its cloud
vent.go(power, [x, y, z]); vent.power = 0.8; vent.every = 4; vent.height; vent.going  // go sets one off now, 1 as usual, and at another place when one is given; set power (0 to 2) from a slider for the strength; going is true while it comes out, such as for more lava. Start again puts it back by itself. It throws only its own pieces: to throw or break things of fx.world call world.blast instead, which draws its own
const land = fx.land(stage, { size: 40, height: (x, z) => y, climate: 'meadow', around: 'hills', trees: 0.5, rocks: 0.4, villages: 0 })  // the ground of any scene in the open and all that lies round it to the horizon: grass, soil, rock, sand and snow by height and slope, woods, stones and hills, light on any computer. Use it for every scene outdoors without fx.city, and lay no ground, hills, trees or sky dome of your own round it: a second sheet on it flickers. size is the side of the square round 0,0 you work in; the land goes on by itself. All is optional. Without height it is level in the middle. climate: meadow, autumn, tropical, savanna, desert, snow, volcanic, moon or mars; around: plain, hills, mountains or sea (an island). trees, rocks and grass from 0 to 1; villages from 0 to 1 are houses, churches and roads on the land beyond the square: give it when people would live there or the request names a village, a farm or the country. Nothing grows through what you set up
- Also: level (the surface of the sea: its shore is sand; hand the land on as fx.water(stage, { size: 40, level: 0, ground: land.heightAt })), treeHeight (a tree is some 8 metres: give it so that trees fit your own things), paint: (x, z) => '#8a7350' or null, a colour for a path, a field or a road, clear: (x, z) => true where nothing is to grow, colors: { grass, grass2, soil, rock, sand, snow }, seed. land.heightAt(x, z) stands things on it. land.crater(x, z, radius, depth) digs a hole and burns what is round it, land.burn(x, z, radius) burns ground, trees and houses; land.reset() puts it back: call it in onRestart
const herd = fx.life(stage, { kind: 'person', count: 12, at: [0, 5], spread: 8 })  // people and animals that walk, rest and graze by themselves on fx.land: person, cow, horse, sheep, deer, dog, elephant, giraffe, camel or bird (which flies in rings). Put some wherever they would be in real life, such as sheep on a meadow, people on a beach or at a market, birds by the sea, and never build one out of balls yourself; none in space, in a diagram or where nobody would be. at and spread are where they are about; path: [[x, z], ...] is a way they go along; walks: false stands still; ground: (x, z) => y where the ground is your own; metre: how many units one metre is, when they are too large or small beside your own things. herd.flee(x, z, radius) makes them run from a place, herd.remove(x, z, radius) takes away those a blast or a wave has reached; both are undone at Start again. herd.members is a list of { x, y, z, gone }
const city = fx.city(stage, { place: 'London', size: 150, night: 0, traffic: 0.5, people: 0.5 })  // a whole city with streets, moving cars, people, trees, windows and roofs, and its suburbs, fields and villages to the horizon, for whatever happens in one or needs one: a disaster, a flight, traffic, a signal, a chase, a sunset, a chart that stands on real houses. People walk its streets by themselves (people, 0 to 1): use no fx.life there, which walks through its houses, but birds. Never build a town out of boxes yourself. A village or a small town is style 'old' or 'low' with a low tallest, or villages of fx.land when it is only seen from afar. It lies on y = 0 round 0,0 and is size units wide, which are 1500 metres: size 150 makes a unit 10 metres, and city.metre is one metre in units
- place is a real city or district of the world, built from the map: give it only when the request names one, as a plain text in quotes right in the call, never a variable, and the best-known part for a skyline ('Manhattan, New York', 'City of London'). It is the one thing from outside that is there, so a request for a real city is no reason to answer CANNOT. Without place the city is invented: style 'modern' (towers), 'old' (a European town) or 'low' (houses with gardens), tallest in metres, park 0 to 1, river: true, seed. Give style also with place, for when the map cannot be read, and never count on a certain building being there. city.real says which it is
- city.buildings is a list of { x, z, width, depth, height, turn, harm, stands }, in units, and city.roads one of { width, points: [[x, z], ...] } for what moves along them. city.heightAt(x, z) is the height of what stands there (0: a street). city.street(0) is { from, to }, two places on a long street, for a camera at eye height (1.7 * city.metre)
- city.view(above) stands the camera so that the city fills the picture on a phone and a wide screen alike; above is how high, in units, what happens over it gets (a cloud, a giant), and 0 or nothing for the city alone. Use it for the opening picture, unless the request asks for another view, and call it after what you added is in the scene. The city is what is to be seen: when a blast, a ring or a range reaches beyond it, still open on the city, let the ring leave the picture and say its size in words. Never work out the distance of the camera from such a radius
- The air is clear by itself, and only the far horizon fades into the horizon of fx.sky. Give fx.city haze: 0 to 1 only when the request asks for fog, mist, smog or dust, and add no THREE.Fog of your own. It has a ground to the horizon already: lay no other under it
- city.hit(x, z, radius, power) harms all within radius, less the farther off, and brings down what is hit hard; call it at each step with the radius the blast, fire or giant has reached, and use what it gives back, the buildings newly hit, for dust and fire. city.change(building, { harm, height, color }) sets one: color shows data, height below its own sinks it, null takes the color back. Hit houses leave stumps, rubble and burnt ground by themselves. city.crater(x, z, radius, depth) digs a real hole with a rim, glowing at its floor, and takes away what stood there: call it once, where something heavy strikes or explodes on the ground, and draw no disc, ring or bowl of your own; depth is optional, and the fallen part of the city is some 5 to 8 times as wide. city.burn(city.hit(x, z, radius, power), 90) sets some of the newly hit houses alight, with flames and smoke for so many seconds; not in a flood or a quake that starts no fires. city.sway(x, z) shakes all in a quake, by so much at 100 metres of height. city.night = 0 to 1 lights the windows: dim the stage and sky with it. city.reset() puts all back: call it in onRestart
- By the sea or in a flood give it ground: false, which leaves its own square alone, and draw a land that is 0 under it and falls away beside it, the same as the ground of fx.water. Let the water run in among the buildings, without sea.block, which would close the narrow streets, and harm each by sea.depthAt beside it. The cars of the city know the water of fx.water by themselves: they stall, float, drift with it round the houses and lie where it leaves them. Write nothing for them
fx.surface('brick', { color: '#9c4f3a', color2: '#b9b0a3' })  // a MeshStandardMaterial with colour, relief and shine: brick, concrete, stone, wood, metal, rust, tiles, panels (plates with rivets), asphalt, grass, earth or fabric. Both colours and any other setting of the material are optional; color2 is that of joints, stains or grain. These are looks only: the materials of fx.world are another list, and what is not named here (snow, ice, glass, rubber) gets a THREE material of your own
fx.box(width, height, depth, edge, size)  // a geometry and not a mesh, for new THREE.Mesh(fx.box(2, 1, 1), material): a box with slightly rounded edges that catch the light, as real things have; edge and size are optional. Use it in place of THREE.BoxGeometry for what is seen from near
fx.fit(geometry, size)                   // lays a texture on any geometry by its real size, one square of it size units wide, so that a long wall is not a stretched one. fx.box does it by itself. It is for flat faces: a ball, a pipe or a lathed shape keeps its own and takes fx.surface(kind, { repeat: 3 }). For an InstancedMesh, make the geometry in its real size and do not scale the copies
fx.texture((u, v, on) => [r, g, b], { width: 512, height: 256, repeat: 1 })  // a THREE texture from 0 to 1 colours; on is the same point on a ball, for a planet without a seam: fx.noise(on.x * 3, on.y * 3, on.z * 3)
fx.noise(x, y, z)                        // -1 to 1, with fine detail
const air = fx.weather(stage, { rain: 0, snow: 0, dust: 0, wind: [0, 0, 0] })  // rain, snow and dust from 0 to 1 and the wind in metres a second, for the whole scene; only when the request or what happens in it has weather. Nothing falls under a roof, what is rained on gets wet, and snow comes to lie. Set air.rain, air.snow, air.dust or air.wind as time goes on; air.reset() in onRestart. It blows smoke, fire, sparks and the things of fx.world along, so a slider for the wind sets air.wind and nothing else: metres a second in all, and with a choice of its direction as well (wind: [Math.cos(a) * v, 0, Math.sin(a) * v]). The sky stays as it is: dim it with fx.sky or sky.change

Physics, for when things fall, hit, roll, stack, swing, float, burn, break or fly by themselves: fx.world does all of it by real rules. Write no gravity, collisions or bounces of your own for solid things.
- Not every page has it. A scene to look at, a model that only turns, an explanation, a chart, or motion along a path you give gets no fx.world: leave it out. A city in a flood needs none either, as its cars know the water by themselves.
const world = fx.world(stage, { place: 'earth' })  // the place follows from the request: earth, moon, mars, space (no weight, no air) or underwater. Optional: gravity: 'none' or [x, y, z] in metres a second squared, wind: [x, y, z] in metres a second, metre: how many units one metre is. A unit is a metre, and in a scene with fx.city its metre: give things their real size, a ball of 0.1 and not of 1, or they seem to fall slowly. What is large in life and small in your scene, such as a mountain, a ship or a tower, needs metre: a hill 20 units high with metre: 0.1 is 200 metres high. Without it stones drop from it like pebbles from a table. Below 0.05 falling things, wind and smoke get too slow to watch. Speeds are in units a second: metres times metre
const box = world.add(mesh, { material: 'wood' })  // any mesh, group or InstancedMesh (which gives a list): its size, shape and weight are worked out from the mesh, so add nothing invisible. material: wood, stone, brick, concrete, metal, glass, ice, rubber, plastic, foam, paper, snow, earth, cloth or jelly; it decides weight, grip, bounce, how it breaks and how it burns. Optional: speed: [x, y, z], spin, weight in kilograms, hot: seconds it glows until it has cooled, with the pieces it breaks into (a stone from a fire, a spark of metal, an ember), bounce, grip, breaks: false (never) or the speed of a hit in metres a second. From here on the world moves the mesh: do not move it yourself, but read mesh.position when you need it
world.add(ground, { fixed: true }); world.floor(0)  // what stays where it is: the ground, walls, a table, a ramp, or something you move yourself and that takes things along. floor is an endless flat one, unseen. The streets and houses of fx.city, fx.land and the land under fx.water are in it already
world.add(flag, { material: 'cloth', pinned: 'left' })  // cloth is a THREE.PlaneGeometry of about 20 by 20 squares with side: THREE.DoubleSide; pinned holds its top, left, right or corners, or (x, y, z) => true for the points it is held at; pinnedTo: a thing that carries it. jelly is any closed shape with some segments
world.pull(planet, strength)  // draws all things to a thing, a mesh or a place, by strength / distance squared: for planets and moons, with place: 'space'. A round path at distance r has the speed Math.sqrt(strength / r)
world.join(a, b, { kind: 'hinge', at: [x, y, z], axis: [0, 0, 1] })  // hinge, ball, rope (length), spring (length, stiffness) or fixed; b null hangs it on the place at. Draw the rope or the spring yourself, between their positions
world.blast([x, y, z], { reach: 8, power: 1 })  // throws, breaks and lights what is near, by what it is made of, harms the houses of a city, and draws its own fire and smoke
box.kick([x, y, z]); box.force([x, y, z]); box.speed = new THREE.Vector3(1, 0, 0); box.move([x, y, z]); box.hold(true); box.break(); box.burn(); box.remove()  // kick adds to its speed at once; force pushes in newtons until force(null); also box.position, box.speed, box.spin, box.weight, box.resting, box.burning, box.broken, box.wet to read
world.onHit(({ a, b, speed }) => { ... }); world.onBreak((thing, pieces) => { ... }); world.look(from, direction)  // look gives { thing, at, away }, the first thing on a line, or null
- Start again puts every thing back by itself, whole and in its place, and takes away what was added later. In onRestart reset only your own counts and what you moved yourself, and add nothing again.
- In fx.water things float, sink, drift and make waves by their weight, with nothing to write. Its waves then go at their real speed too, which is slow across a wide sea: keep the water small, or begin near.
- At most 1000 things move at once. Many alike are one InstancedMesh.

Under every page that moves is a player that is not yours: Play and Pause, Start again, a timeline and the speed. It holds the time of stage.onFrame, requestAnimationFrame, setTimeout, setInterval and performance.now, so take the time from those and never from new Date().
- Write no button for Pause, Play, Start again or Restart, no speed of playback and no clock of the time played, unless the request asks for one of them by name.
- Start again keeps what the owner has set: give it onRestart(() => { ... }), which is there already, once. It puts everything the page simulates back to its start with the inputs as they are now: positions, counts, trails, charts and your own sum of the time to 0; clear timers that still wait; smoke.clear() and sea.reset() where there are any. The time of stage.onFrame begins at 0 again by itself; that of requestAnimationFrame and performance.now goes on.
- An input changes the picture at once, also while the page stands still: in its input event work out what depends on it and draw it, without waiting for time to pass.
- The page opens standing still on its first picture, before anything has moved. Make that a good picture: everything is in place and drawn, and the camera sees what is about to happen. Never wait with a timer to build or draw the start.

Code to read, change and run, when the request is for code, a function, a program or an algorithm:
<div id="code"></div>
codepad(document.getElementById('code'), { code: '...', height: 260 })  // an editor with Start and Stop, a terminal that can be hidden, and room for a picture and sliders: write none of those. The code is a string of JavaScript
- In it, print(...) writes to the terminal, await sleep(ms) waits and await ask('Name?') reads a line. A long loop awaits sleep(0) now and then, so that Stop works.
- const g = picture(640, 420) in the code gives it a 2D canvas context of that size in pixels, shown under the editor and emptied by each call: draw on it with g.fillRect, g.stroke or g.putImageData. Only a program whose result is to be seen calls it, and the page needs no canvas, no script and no button of its own for it. For many pixels fill one ImageData and put it once, and keep one run under half a second, so that a slider feels alive; an animation draws, awaits sleep(16) and draws again.
- const zoom = slider('Zoom', 1, { min: 1, max: 50, step: 0.5 }) in the code shows a slider with that label and start and gives its value. When it is moved the whole program runs again with the new one: call it at the top, for the two to five values worth varying, and listen to nothing.
- It is JavaScript whatever language was asked for: say so in a line below when that is another. The code is clear, with short comments.

` + rules.aims + `How it looks:
- The page is 280 to 1200 pixels wide and ` + rules.tall + `. Fit any width: give no box a width in pixels, only max-width: 100%. Do not use 100vh or position: fixed, and give a canvas a height in pixels. Do not draw a title or a box round the whole page: both are there.
` + themeHelp + `- Ready classes: row (a line that wraps), grid (equal columns that fit the width), card (a box), big (a large figure), muted (quiet text), primary (the main button).
- Put the controls in one row under the drawing, each with a label and its value beside it.

How it works:
- Finish it: every control the request names is there and does something, and it works by keyboard and touch. For a loop that draws use stage.onFrame, or requestAnimationFrame on a 2D canvas, and never write a loop that can run forever.
- A simulation moves in small fixed steps of time, several for each frame if it needs them, so that it stays stable. Give what it simulates its real rules, and say in a short line below what is simplified.
- State lives in variables and is gone on a reload; nothing can be kept.
` + safeText + `- ` + rules.length + ` Write no comments outside a codepad's code, and build anything that repeats in a loop. Plan briefly, then write.

Reply in one of two ways:
1. One fenced code block (` + "```html" + `) holding the whole experiment, and nothing after it.
2. A single line starting with "CANNOT: " and the reason, when the request needs the internet, a file, live data or something else the rules above forbid.`
}

// noun is what is being written, in the builder's texts.
func (a Ask) noun() string {
	if a.Experiment {
		return "experiment"
	}
	return "widget"
}

func (a Ask) one() string {
	if a.Experiment {
		return "an experiment"
	}
	return "a widget"
}

func (a Ask) system() string {
	if a.Experiment {
		return ExperimentPrompt(a.Purpose)
	}
	return SystemPrompt
}

// given is what follows the request: what the widget will be handed and may keep, and the help with depth. An experiment's is all in its system prompt.
func (a Ask) given() string {
	if a.Experiment {
		return ""
	}
	return readingsText(a.Readings) + a.depthText()
}

// errorKinds are the kinds of error a page may report of what it runs. Its own words about an error are never passed on (ADR-0160).
var errorKinds = []string{"Error", "TypeError", "ReferenceError", "RangeError", "SyntaxError", "URIError", "EvalError"}

// FixRequest asks for the code to be mended where the browser stopped: the kind of the error, and the line of the script as the frame counts it (0 when the
// browser did not say). False when that is no kind of error.
func FixRequest(code, name string, line int) (string, bool) {
	if !slices.Contains(errorKinds, name) {
		return "", false
	}
	request := "find and fix what stops it. When it runs, the browser raises a " + name
	script, _ := joinScripts(code, blankComments(code))
	if line < 1 || line > 1+strings.Count(script, "\n") {
		return request, true
	}
	if at := lineAt(script, line); at != "" {
		request += " at this line of its script: " + at
	}
	return request, true
}
