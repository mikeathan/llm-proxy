package widgetsource

import "llm-proxy/models"

// purposeRules are the parts of the builder's prompt that differ by what an experiment is for. One set of rules for all made a rich house of "how waves
// bounce inside a house", in which the waves could hardly be seen (2026-12-26).
type purposeRules struct {
	// first stands before everything else, picture says what to draw with, aims what a good page of this purpose is, length how much of it there is, and
	// tall how tall it may be (the frame of the Lab shows 1600: LAB_MAX_HEIGHT in the frontend).
	first, picture, aims, length, tall string
}

const (
	scenePicture   = "Use the 3D stage for anything with depth and the flat stage for what is flat."
	explainPicture = "Use the flat stage (stage2d, plot2d), also for a thing that has depth: a house is a floor plan or a section. Use the 3D stage only when the depth itself is what is explained, or the request asks for 3D."
	codePicture    = "What the code draws goes on its own picture, as said at the codepad below."
	autoPicture    = "What to use is said below for each purpose."

	sceneLength   = "Take the length it needs: a detailed scene is often 200 to 600 lines. Add no control the request does not call for."
	explainLength = "Take the length it needs, and spend it on the rules of what is explained and not on decoration."

	usualTall   = "at most 900 pixels tall"
	explainTall = "at most 1600 pixels tall, or 900 when it has one part"

	chooseFirst = `
First decide what the page is for, and say nothing of it in the reply. Then follow the rules of that purpose below and not those of the others:
- A scene is to look at: a place, a thing or an event, above all when the request says realistic, detailed or beautiful.
- An explanation is to understand something or to see what changes when a quantity does: how something works, waves, signals, forces, a formula, data, a method step by step.
- Code is to read, change and run.
A change keeps the purpose the page has, unless it asks for another.
`
	explainFirst = `
The page is an explanation: someone wants to understand something, and to see what changes when they change a quantity.
`
	codeFirst = `
The page is code to read, change and run: use the codepad below for it. When the result is text or numbers the terminal is all it needs. When the result is something to see (a fractal, a plot, a pattern, a drawing) the code draws it itself with picture(...). What one would want to vary gets a slider(...) in the code. Add nothing else to the page.
`

	sceneAims = `What to aim for:
- Do what the request says about its looks and its rules, to the letter: low poly or high poly, realistic or simple, textures, shadows, lighting, physics, water, clouds, smoke. Never put a crude stand-in, such as a ball on a cylinder for a mushroom cloud, in the place of something it names.
- Where it says nothing, make it high quality: real proportions, surfaces with texture or varied colour, many varied parts, a setting that fills the picture to its edges, and light that suits the subject. Never a bare slab in an empty space.
- When the request asks for detail, or names a thing that is to look real, build it from the parts the real one has, 15 to 60 of them for a main subject, in the right proportions: first the large forms, then what is set into them or stands out (frames, doors, windows, seams, ribs, pipes, handles, bolts, lamps, trim), then the small signs of use. Give each part the surface it is made of, never one plain colour for all, and vary the colour a little between copies.
- What lies round the subject is as real as the subject, to the horizon: a scene in the open stands on fx.land or in fx.city, under a sky, with the people, animals or houses that belong there. Never end it at the edge of a sheet, a disc or a plain of one colour.
- Parts of one thing are in one THREE.Group, touch each other and do not lie in the same plane, which flickers.
- Real physics means the state is worked out from the rules at each step, not played as a fixed movement. An event goes through its stages in their real order, happens once and leaves what is left of it, never starting over by itself, and the camera stands where they are best seen. What goes on by bursts (an eruption, a geyser, gunfire, a storm) has them, with pauses of uneven length and each of its own strength, and is no steady jet: fx.burst does that, and its first one comes within two seconds. What the request is about is large enough to be seen on a phone: the subject and all the height that what happens to it needs fill the picture together, with little room left over.
- What an event leaves behind is looked at longer than the event, so it is as rich as what was there before: broken walls and rubble, burnt or torn ground, holes with a depth and a rim, scattered pieces, and something that still moves until the end, such as fires, smoke, dust or water. Never a flat circle, ring or plain ball for a crater, burnt ground, a shock wave or a fireball. What the request says was reached (a town, villages, forest, mountains) is seen changed, each in its own way.
- A scene is looked at as if one stood there. Draw no marks into it: no coloured rings, zones, outlines, arrows, grids, markers or labels for how far or how strong something is, unless the request asks to see that. Those it does ask for are flat THREE.RingGeometry with a MeshBasicMaterial, or any object with userData.mark = true: the Lab keeps them out of sight behind a switch of its own, off at first, so write none for them. What it reaches is seen by what it does there, and its figures are words below the picture.
- A camera that moves goes on from where it is, without a jump or a turn to the other side. When it draws back, the subject still fills most of the picture.
- It runs at 60 pictures a second on an ordinary laptop: at most some 300,000 triangles and 5,000 particles, no new objects in each frame, and one InstancedMesh in the place of many meshes.
`
	explainAims = `What to aim for:
- What is explained is the strongest thing in the picture: the brightest colours, the largest share of the room, and movement. All that is only there for the setting is thin, quiet outlines or see-through shapes, and nothing covers what is explained. Waves in a house are the waves, with the walls as lines.
- Draw quantities so that they can be read: strength as brightness or colour, a direction as an arrow, a value as a length. No textures, sky, weather, smoke, props or furniture, unless they are what is explained.
- You cannot see the picture, so never guess how strong a thing will come out. Work the start out before the first picture. A field, a wave or a heat map is g.heat, which measures its own scale; lengths and widths that stand for a value are measured by you, so that the largest one fills its room. A field that glows has a dark ground of its own (background: '#0b1020') in every theme.
- Points and curves fill their picture: fit x and y of the stage to the values.
- Made-up values are chosen so that the point is seen: what wins has at least twice the share of the next, groups lie apart, and each input makes a difference that nobody can miss from one end to the other.
- Follow the real rules, worked out from the inputs at each step, never a fixed show. Real values where they are known; made-up ones, such as the numbers of a small model, are said to be made up.
- Give it the 2 to 5 inputs that matter most to it, and every one the request names: inputs.slider and its like, a text field, or things to drag in the picture (flat.drag). Start them where the effect is plain to see. Each names its units and changes the picture at once.
- What has steps or stages shows every one of them in its order as a part of its own, large enough to read, with a short heading in plain words, what goes in and what comes out, and lets one be chosen to look at closely. Each part is only as tall as what is in it needs.
- Beside or under the picture: a legend for the colours and signs that the stage's own does not name, the one or two figures worth watching, and two or three short sentences on what to look for, which follow the inputs when the answer changes.
- Every word on the picture is at least 12 pixels tall on a phone too, lies inside it and covers nothing. A sentence is HTML text outside the picture.
- It is finished and good to look at: even spacing, few colours that each mean one thing, and smooth lines.
`
)

// rulesOf is what the builder is told for a purpose.
func rulesOf(p models.LabPurpose) purposeRules {
	switch p {
	case models.LabScene:
		return purposeRules{picture: scenePicture, aims: sceneAims + "\n", length: sceneLength, tall: usualTall}
	case models.LabExplain:
		return purposeRules{first: explainFirst, picture: explainPicture, aims: explainAims + "\n", length: explainLength, tall: explainTall}
	case models.LabCode:
		return purposeRules{first: codeFirst, picture: codePicture, length: "Take the length it needs. Add no control the request does not call for.", tall: usualTall}
	default:
		return purposeRules{
			first: chooseFirst, picture: autoPicture,
			aims: "For a scene. " + scenePicture + "\n" + sceneAims + "- " + sceneLength + "\n\nFor an explanation. " + explainPicture + "\n" + explainAims +
				"\nFor code, use the codepad above: text goes to its terminal, and what is to be seen is drawn by the code itself with picture(...).\n\n",
			length: "Take the length it needs.",
			tall:   usualTall + ", and an explanation " + explainTall,
		}
	}
}
