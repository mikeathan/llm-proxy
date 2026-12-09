package prompts

import (
	"io/fs"
	"strings"
	"testing"
)

// Every shipped profile must render with no placeholder left: a literal {{name}} would reach the model as text.
func TestRenderPlaceholders_NoBuiltinProfileKeepsOne(t *testing.T) {
	entries, err := fs.ReadDir(BuiltinProfileFiles, "profiles")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := BuiltinProfileFiles.ReadFile("profiles/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if out := RenderPlaceholders(string(b)); strings.Contains(out, "{{") {
			t.Errorf("%s keeps an unfilled placeholder", e.Name())
		}
	}
}

// The PICTURES line names the list, the fields and every shape the canvas draws, from the contract.
func TestRenderPlaceholders_SceneLineNamesEveryShape(t *testing.T) {
	b, err := BuiltinProfileFiles.ReadFile("profiles/general.md")
	if err != nil {
		t.Fatal(err)
	}
	var out string
	for _, l := range strings.Split(RenderPlaceholders(string(b)), "\n") {
		if strings.HasPrefix(l, "PICTURES.") {
			out = l
		}
	}
	c := sceneContractOnce()
	want := `{` + strings.Join(c.SceneFields, ",") + `,"` + c.List + `":[{` + strings.Join(c.Fields, ",") + `}]}`
	if !strings.Contains(out, want) {
		t.Errorf("General profile lacks the scene format %s", want)
	}
	for _, shape := range c.Shapes {
		if !strings.Contains(out, shape) {
			t.Errorf("General profile does not name the shape %q", shape)
		}
	}
	for _, word := range append(append([]string{}, c.Materials...), c.Lightings...) {
		if !strings.Contains(out, word) {
			t.Errorf("General profile does not name the material or lighting %q", word)
		}
	}
}

// Every extra the scene accepts is taught to a message about a scene, one line each, and the note stays small.
func TestSceneTopicsNote_NamesEveryTopicAndStaysSmall(t *testing.T) {
	note := SceneTopicsNote()
	if !strings.HasPrefix(note, ContextNotePrefix) {
		t.Errorf("the note does not open with ContextNotePrefix: %q", note)
	}
	for _, topic := range sceneContractOnce().Topics {
		if topic.Name == "" || topic.Use == "" || len(topic.Example) == 0 || !strings.Contains(note, topic.Use) {
			t.Errorf("topic %q is incomplete or missing from the note", topic.Name)
		}
		if len(topic.Use) > 200 {
			t.Errorf("topic %q teaches in %d characters, over the 200 a line may take", topic.Name, len(topic.Use))
		}
	}
	if len(note) > 800 {
		t.Errorf("the scene note is %d characters, over the 800 budget", len(note))
	}
}
