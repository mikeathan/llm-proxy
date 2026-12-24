package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/models"

	stacksdk "llm-proxy-stacks/sdk"
)

// placesCardKind is the chat card that shows a kept result on a map; the frontend's card table has the same word.
const placesCardKind = "places_map"

// placesToolModule offers the assistant the Places stack's one tool, places_nearby. It is for attended runs only: what is around the owner says where they
// are, and an unattended automation may be steered by content it read. It is offered only while the module is on. The model reads names and distances; the
// owner's card gets the id of the kept result and nothing else, so no coordinate is written into a conversation.
func placesToolModule(h *stackHost) toolregistry.Module {
	moduleID := h.stack.Manifest().Modules[0].ID
	available := func(ctx context.Context) bool {
		if models.IsUnattendedRun(ctx) {
			return false
		}
		st, ok := h.Module(ctx, moduleID)
		return ok && st.Enabled
	}
	nearby := func(ctx context.Context, rawArgs string) (any, error) {
		// A module's Available hides its tools from the model; it does not stop a call that names one, so the handler checks it too.
		if !available(ctx) {
			return nil, toolregistry.ErrToolNotInternal
		}
		out, err := h.stack.CallTool(ctx, models.ToolPlacesNearby, json.RawMessage(cmp.Or(rawArgs, "{}")))
		if err != nil {
			var coded *stacksdk.Error
			if errors.As(err, &coded) {
				return nil, errors.New(coded.Message)
			}
			return nil, fmt.Errorf("the Places stack could not answer: %w", err)
		}
		text, mapID, err := placesAnswer(out)
		if err != nil || mapID == "" {
			return text, err
		}
		data, err := json.Marshal(map[string]string{"id": mapID})
		if err != nil {
			return nil, fmt.Errorf("failed to write the map card: %w", err)
		}
		return models.ToolCardResult{Text: text, Kind: placesCardKind, Data: data}, nil
	}
	return toolregistry.Module{
		Handlers:  map[string]toolregistry.ToolHandler{models.ToolPlacesNearby: nearby},
		Available: available,
	}
}

// useStackTools gives the assistant the tools of the two stacks whose tools are part of the core's own table; a stack that could not be hosted has none.
func useStackTools(r *toolregistry.LocalToolRegistry, newsroom, places *stackHost) {
	if newsroom != nil {
		r.Use(newsroomToolModule(newsroom))
	}
	if places != nil {
		r.Use(placesToolModule(places))
	}
}
