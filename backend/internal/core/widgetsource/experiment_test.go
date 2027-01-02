package widgetsource

import (
	"strings"
	"testing"

	"llm-proxy/models"
)

func TestExperiment_IsToldOfTheLibraryAndNotToProjectByHand(t *testing.T) {
	system, user := Ask{Request: "a turning 3D globe", Experiment: true}.Prompt()
	for _, want := range []string{"stage3d(", "THREE", "reaches everything by itself", "EdgesGeometry", "no network at all", "addEventListener", "var(--accent)", "fx.water(", "fx.strike(", "fx.bombs", "well past the everyday", "fx.land(", "form: 'island'", "land.shoreAt(", "woods: [{ x, z, radius", "outcrops:", "'valley'", "'river'", "islets", "shelf: { width, depth }", "Give it only when the request asks for one in its words", "never add one because there is a sea", "Take both numbers from the request", "land.summit", "draw no splash", "fx.life(", "villages", "People walk its streets by themselves", "lay no ground, hills, trees or sky dome", "sea.block(", "fx.liquid(", "thick.source(", "Never draw such a flow as balls", "With from: y it is poured from that height", "carries the things of fx.world along", "hot: seconds it glows", "a slider for the wind sets air.wind", "needs metre", "is no steady jet", "fx.city(", "city.view(", "stall, float, drift", "sky.change(", "a clear, sunny day", "haze: 0 to 1", "no reason to answer CANNOT", "poly: 'low'", "never starting over by itself", "fx.particles(", "codepad(", "= picture(", "= slider(", "low poly or high poly", "make it high quality", "a player that is not yours", "standing still on its first picture", "fx.surface(", "fx.box(", "a geometry and not a mesh", "city.crater(", "city.burn(", "stage.fly(", "stage.follow(", "What an event leaves behind", "These are looks only", "When the request asks for detail", "onRestart(", "fx.world(", "gets no fx.world", "fx.weather(", "add nothing again", "never goes under the ground", "below: true", "stage2d(", "plot2d(", "g.heat(", "flat.drag(", "inputs.slider(", "inputs.choice(", "inputs.switch(", "inputs.button(", "fx.space(", "space.planet(", "fx.beam(", "air.strike("} {
		if !strings.Contains(system, want) {
			t.Errorf("the system prompt lacks %q", want)
		}
	}
	for _, never := range []string{"write WebGL yourself", "dashboard card", "most widgets", "Keep it short", "and no more", "has a Pause button", "stage.paused", "map tile", "Put the controls in one row", "pixel ratio"} {
		if strings.Contains(system, never) {
			t.Errorf("the system prompt holds %q", never)
		}
	}
	if !strings.HasPrefix(user, "The experiment: a turning 3D globe\n") {
		t.Errorf("user = %q", user)
	}
	for _, never := range []string{"const place", "widgetMemory", "widget"} {
		if strings.Contains(user, never) {
			t.Errorf("the request holds %q", never)
		}
	}
}

func TestExperiment_AChangeAndARepairKeepTheLibrary(t *testing.T) {
	ask := Ask{Request: "make it red", Previous: "<div></div>", Experiment: true}
	system, user := ask.Prompt()
	again, repair := ask.Repair("<p></p>", "it is broken")
	if system != ExperimentPrompt(models.LabAuto) || again != system {
		t.Error("a change or a repair is not told of the library")
	}
	if !strings.Contains(user, "This is the experiment now") || !strings.Contains(user, "<div></div>") || !strings.Contains(repair, "You were asked to change an experiment: make it red") {
		t.Errorf("user = %q, repair = %q", user, repair)
	}
}

// The library is there before the script runs, so what the check has against a widget that imports holds here too, and its globals are no fault.
func TestExperiment_TheCheckKnowsTheLibraryIsThere(t *testing.T) {
	ask := Ask{Request: "a cube", Experiment: true}
	good := "<div id=\"view\"></div><script>const stage = stage3d(document.getElementById('view'), { height: 420 })\nstage.scene.add(new THREE.Mesh(new THREE.BoxGeometry(1, 1, 1)))</script>"
	if d := ask.Check(good); d.Words != "" {
		t.Errorf("doubt = %q", d.Words)
	}
	if d := ask.Check("<script type=\"module\">import * as THREE from 'three'</script>"); !strings.Contains(d.Words, "imports a file") {
		t.Errorf("doubt = %q", d.Words)
	}
}

func TestFixRequest(t *testing.T) {
	code := "<p>x</p>\n<script>\nconst a = 1\nnothing.here()\n</script>"
	got, ok := FixRequest(code, "TypeError", 3)
	if !ok || !strings.Contains(got, "a TypeError at this line of its script: nothing.here()") {
		t.Errorf("%q, %v", got, ok)
	}
	if got, ok := FixRequest(code, "Error", 0); !ok || !strings.HasSuffix(got, "raises a Error") {
		t.Errorf("%q, %v", got, ok)
	}
	if _, ok := FixRequest(code, "my secret 42", 1); ok {
		t.Error("a word that is no kind of error was taken")
	}
	if got, _ := FixRequest(code, "TypeError", 99); strings.Contains(got, "at this line") {
		t.Errorf("a line that is not there was quoted: %q", got)
	}
}

// What a page is for decides how it is drawn: the rules that make a scene rich hide what an explanation is about (a house with waves in it, 2026-12-26).
func TestExperiment_EachPurposeIsHeldToItsOwnRules(t *testing.T) {
	const rich, clear, noControl, choose = "Never a bare slab in an empty space", "is the strongest thing in the picture", "Add no control the request does not call for", "First decide what the page is for"
	for _, c := range []struct {
		purpose     models.LabPurpose
		holds, none []string
	}{
		{models.LabAuto, []string{choose, rich, clear, noControl}, nil},
		{models.LabScene, []string{rich, noControl, "Draw no marks into it", "Use the 3D stage for anything with depth", "to the horizon: a scene in the open"}, []string{choose, clear, "What is far off needs less"}},
		{models.LabExplain, []string{clear, "2 to 5 inputs", "names its units", "never guess how strong", "Use the flat stage (stage2d"}, []string{choose, rich, noControl, "Draw no marks into it", "Use the 3D stage for anything with depth", "15 to 60 of them"}},
		{models.LabCode, []string{"codepad(", noControl, "the terminal is all it needs", "draws it itself with picture("}, []string{choose, rich, clear, "Use the 3D stage for anything with depth"}},
	} {
		first, _ := Ask{Request: "a house", Experiment: true, Purpose: c.purpose}.Prompt()
		change := Ask{Request: "red", Previous: "<p>x</p>", Experiment: true, Purpose: c.purpose}
		changed, _ := change.Prompt()
		repaired, _ := change.Repair("<p></p>", "it is broken")
		if changed != first || repaired != first {
			t.Errorf("%q: a change or a repair is held to other rules", c.purpose)
		}
		for _, want := range c.holds {
			if !strings.Contains(first, want) {
				t.Errorf("%q lacks %q", c.purpose, want)
			}
		}
		for _, never := range c.none {
			if strings.Contains(first, never) {
				t.Errorf("%q holds %q", c.purpose, never)
			}
		}
	}
}
