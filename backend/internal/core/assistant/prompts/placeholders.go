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
	List    string            `json:"list"`
	Fields  []string          `json:"fields"`
	Shapes  []string          `json:"shapes"`
	Aliases map[string]string `json:"aliases"`
}

var sceneContractOnce = sync.OnceValue(func() sceneContract {
	var c sceneContract
	if err := json.Unmarshal(sceneContractJSON, &c); err != nil || c.List == "" || len(c.Fields) == 0 || len(c.Shapes) == 0 {
		panic("prompts: embedded scene contract is malformed") // an embed that cannot be read is a build defect
	}
	return c
})

// RenderPlaceholders fills the {{name}} placeholders a built-in profile may hold: {{scene_format}} (the JSON shape of a
// scene) and {{scene_shapes}} (the solids it can draw, written box|sphere|...). Text without a placeholder is returned as it is.
func RenderPlaceholders(text string) string {
	if !strings.Contains(text, "{{") {
		return text
	}
	c := sceneContractOnce()
	return strings.NewReplacer(
		"{{scene_format}}", `{"`+c.List+`":[{`+strings.Join(c.Fields, ",")+`}]}`,
		"{{scene_shapes}}", strings.Join(c.Shapes, "|"),
	).Replace(text)
}
