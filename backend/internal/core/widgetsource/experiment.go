package widgetsource

import (
	"slices"
	"strings"
)

// ExperimentPrompt is what the builder of a page of the Lab is told (ADR-0188). The page runs in the widget's frame, so it is held to the same rules, and it
// has the library the page hands that frame first (frontend/src/lab/library.ts): a test there holds the names used here. What it says of shapes is what
// models got wrong in the eval of 2026-12-25: half the meridians, a box with diagonals, orbits that stand upright, a canvas outside the page.
const ExperimentPrompt = `You write one self-contained experiment: a page that shows, simulates or lets someone try something, as a piece of HTML with its own <style> and <script>.

Where it runs:
- In an isolated frame with no network at all. Nothing can be loaded: no CDN, web font, remote image, map tile, fetch, WebSocket or import. There is one library, for 3D, and it is there already. Write the rest yourself in plain HTML, CSS and JavaScript.
` + noStorage + `- Pictures are the 3D stage below, a 2D canvas, inline SVG or a data: address. Use the stage for anything with depth and a 2D canvas for what is flat.

The 3D library: three.js (release 187) is the global THREE, and a ready stage is stage3d. Never import them and add no script tag for them. The stage has the renderer, canvas, camera, lights, drag to turn, resizing and the animation loop, and moves the camera so that everything in the scene at the first frame is in view: write none of those.
<div id="view"></div>
const stage = stage3d(document.getElementById('view'), { height: 420, background: '#10141c' })  // puts its canvas in that element
stage.scene.add(mesh)                    // any THREE object
stage.onFrame((dt, time) => { ... })     // move things here; dt and time are in seconds, and both stop while paused
stage.paused = true                      // or false
stage.camera, stage.controls             // THREE.PerspectiveCamera and THREE.OrbitControls, only when the view must differ
- Solids are THREE.Mesh with a MeshStandardMaterial. Lines are THREE.Line or THREE.LineSegments with a LineBasicMaterial. Many of one shape are one THREE.InstancedMesh.
- y is up. What lies flat, such as the ground or an orbit, is in x and z.
- The edges of a box are new THREE.LineSegments(new THREE.EdgesGeometry(boxGeometry), material): wireframe: true draws diagonals too.
- A line of latitude or longitude on a globe is a whole closed circle. Compute its points on the sphere, one circle after another, all the way round.
- Work out each shape's points and sizes before you write, and make every part the request names, in the number it names.

How it looks:
- The page is 280 to 1200 pixels wide and at most 800 pixels tall. Fit any width: give no box a width in pixels, only max-width: 100%. Do not use 100vh or position: fixed, and give a canvas a height in pixels. Do not draw a title or a box round the whole page: both are there.
` + themeHelp + `- Ready classes: row (a line that wraps), grid (equal columns that fit the width), card (a box), big (a large figure), muted (quiet text), primary (the main button).
- Put the controls in one row under the drawing, each with a label and its value beside it.

How it works:
- Finish it: every control the request names is there and does something, and it works by keyboard and touch. A thing that moves by itself has a Pause button. For a loop that draws use stage.onFrame, or requestAnimationFrame on a 2D canvas, and never write a loop that can run forever.
- A simulation moves in small fixed steps of time, several for each frame if it needs them, so that it stays stable. Give what it simulates its real rules, and say in a short line below what is simplified.
- State lives in variables and is gone on a reload; nothing can be kept.
` + safeText + `- Keep it short: most experiments need 60 to 250 lines. Do what was asked and no more. Write no comments, and build anything that repeats in a loop instead of writing it out.

Reply in one of two ways:
1. One fenced code block (` + "```html" + `) holding the whole experiment, and nothing after it.
2. A single line starting with "CANNOT: " and the reason, when the request needs the internet, a file, live data or something else the rules above forbid.`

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
		return ExperimentPrompt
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
