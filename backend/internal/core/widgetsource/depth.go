package widgetsource

import "regexp"

// A model that is told to "project points" may leave the third dimension out: MiniCPM5 drew a globe as flat rings that turned like a wheel, twice
// (conv_20261225100325). So the one step that every 3D drawing shares is given as code to copy, as the flow class is for steps. It knows no shape.

// solidWords are the words of a request for a drawing with depth. A picture in 3D of another kind is drawn without the help, as before.
var solidWords = regexp.MustCompile(`(?i)\b(?:3[- ]?d|three[- ]dimensional|globes?|spheres?|spherical|cubes?|torus|polyhedr\w+)\b`)

// depthHelp is told to the builder of such a widget only: the others need the room.
const depthHelp = `
For 3D on a 2D canvas copy this. It turns a point about the upright axis, tilts it towards the viewer and gives its place on the canvas:

const reach = Math.max(...points.map((p) => Math.hypot(...p))), size = 0.45 * Math.min(W, H) / reach
const place = ([x, y, z], turn, tilt) => {
  const side = x * Math.cos(turn) + z * Math.sin(turn), front = z * Math.cos(turn) - x * Math.sin(turn)
  return { x: cx + size * side, y: cy - size * (y * Math.cos(tilt) - front * Math.sin(tilt)), depth: y * Math.sin(tilt) + front * Math.cos(tilt) }
}

- points is every point [x, y, z] of the whole drawing round its middle [0, 0, 0], with y up. cx, cy is the middle of the canvas and W, H its size, so whatever the shape is, it fits as it turns.
- First work out the shape's points in all three dimensions, without the turn. At each frame put every point through place and join the results: never add the turn to an angle on the canvas, which only spins a flat picture. A tilt of 0.4 shows it is solid.
- depth above 0 is the near side: draw what is behind first and fainter.
`

// depthText is the help with 3D for a request that asks for it.
func (a Ask) depthText() string {
	if solidWords.MatchString(a.Request) {
		return depthHelp
	}
	return ""
}
