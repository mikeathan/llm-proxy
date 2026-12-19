package main

import (
	"encoding/json"

	"llm-proxy/internal/core/scriptsource"
)

// ShapeOf is the product's own description of a source's structure (core/scriptsource), so the eval shows the model exactly what a product
// would: keys, JSON types and a "?" on a key some object lacks, never a value.
func ShapeOf(docs ...json.RawMessage) (string, error) { return scriptsource.ShapeOf(docs...) }
