package prompts

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

// A profile may name a format or a list that other code owns (the shape words the 3D canvas draws). It writes a {{placeholder}}
// and the value comes from the one contract both sides read, so the prompt cannot drift from the code (pitfall 88, ADR-0125). The
// contract file is read by the frontend's tests too (scenePrompt.test.ts), which hold the canvas to the same words.

//go:embed scene_contract.json
var sceneContractJSON []byte

type sceneContract struct {
	List            string            `json:"list"`
	SceneFields     []string          `json:"scene_fields"`
	Fields          []string          `json:"fields"`
	Shapes          []string          `json:"shapes"`
	Aliases         map[string]string `json:"aliases"`
	Materials       []string          `json:"materials"`
	MaterialAliases map[string]string `json:"material_aliases"`
	Lightings       []string          `json:"lightings"`
	LightingAliases map[string]string `json:"lighting_aliases"`
}

var sceneContractOnce = sync.OnceValue(func() sceneContract {
	var c sceneContract
	if err := json.Unmarshal(sceneContractJSON, &c); err != nil || c.List == "" || len(c.SceneFields) == 0 || len(c.Fields) == 0 || len(c.Shapes) == 0 || len(c.Materials) == 0 || len(c.Lightings) == 0 {
		panic("prompts: embedded scene contract is malformed") // an embed that cannot be read is a build defect
	}
	return c
})

// RenderPlaceholders fills the {{name}} placeholders a built-in profile may hold: {{scene_format}} (the JSON shape of a
// scene: its own fields, then the list of solids and their fields), {{scene_shapes}} (the solids it can draw, written box|sphere|...),
// {{scene_materials}} and {{scene_lightings}} (the surface and light words, written the same way). Text without a placeholder is returned as it is.
func RenderPlaceholders(text string) string {
	if !strings.Contains(text, "{{") {
		return text
	}
	c := sceneContractOnce()
	return strings.NewReplacer(
		"{{scene_format}}", `{`+strings.Join(c.SceneFields, ",")+`,"`+c.List+`":[{`+strings.Join(c.Fields, ",")+`}]}`,
		"{{scene_shapes}}", strings.Join(c.Shapes, "|"),
		"{{scene_materials}}", strings.Join(c.Materials, "|"),
		"{{scene_lightings}}", strings.Join(c.Lightings, "|"),
	).Replace(text)
}
