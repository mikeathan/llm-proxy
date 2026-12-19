package main

import (
	"encoding/json"
	"fmt"

	"llm-proxy/internal/core/scriptsource"
)

// systemPrompt is the product's builder prompt (core/scriptsource): the eval measures exactly what a product would send.
const systemPrompt = scriptsource.SystemPrompt

// BuildPrompt returns the system and user messages for a case. The user message holds the request and the shape of the case's inputs; no
// value of any input is in it.
func BuildPrompt(c Case) (system, user string, err error) {
	docs := make([]json.RawMessage, len(c.Inputs))
	for i, in := range c.Inputs {
		docs[i] = in.Data
	}
	shape, err := ShapeOf(docs...)
	if err != nil {
		return "", "", fmt.Errorf("case %s: %w", c.ID, err)
	}
	system, user = scriptsource.BuildPrompt(c.Request, shape)
	return system, user, nil
}
