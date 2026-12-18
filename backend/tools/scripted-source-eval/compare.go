package main

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
)

// numberTolerance is how far two numbers may differ and still be the same answer: it absorbs float noise (49596.36000000001), not a wrong
// rounding, because the requests state the rounding they want.
const numberTolerance = 1e-6

// JSONEqual reports whether got and want are the same JSON value: objects ignore key order, lists keep theirs, numbers match within
// numberTolerance. A got that is not exactly one JSON document is never equal.
func JSONEqual(got, want []byte) bool {
	g, ok := decodeOne(got)
	if !ok {
		return false
	}
	w, ok := decodeOne(want)
	if !ok {
		return false
	}
	return equalValue(g, w)
}

func decodeOne(b []byte) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader(b))
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	if dec.More() {
		return nil, false
	}
	return v, true
}

func equalValue(a, b any) bool {
	switch x := a.(type) {
	case float64:
		y, ok := b.(float64)
		return ok && math.Abs(x-y) <= numberTolerance
	case map[string]any:
		y, ok := b.(map[string]any)
		return ok && equalObject(x, y)
	case []any:
		y, ok := b.([]any)
		return ok && equalList(x, y)
	default:
		return reflect.DeepEqual(a, b)
	}
}

func equalObject(x, y map[string]any) bool {
	if len(x) != len(y) {
		return false
	}
	for k, v := range x {
		w, ok := y[k]
		if !ok || !equalValue(v, w) {
			return false
		}
	}
	return true
}

func equalList(x, y []any) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if !equalValue(x[i], y[i]) {
			return false
		}
	}
	return true
}
