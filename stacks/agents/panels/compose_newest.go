// compose_newest.go — a record that wraps its newest reading, as home hubs answer: {"device": "attic", "property": "humidity", "values": [{"time": …, "value": 61}]}.
// As rows it is a table of names with no value in it (2026-12-24, ADR-0177), so each such record is shown as its value.
package panels

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// maxNewest is how many of them are a piece each; more stay a table.
const maxNewest = 4

// measureKeys name what a record measures, before the thing it measures it of; timeKeys when.
var (
	measureKeys = []string{"property", "expose", "metric", "measure", "field", "name", "label"}
	timeKeys    = []string{"time", "timestamp", "at", "date"}
)

// addNewest adds a piece for each record of a list that wraps one reading, and says whether they all did.
func (c *composer) addNewest(list []any, path string) bool {
	if c.ranking || len(list) > maxNewest {
		return false
	}
	var pieces []Piece
	for i, it := range list {
		record, _ := it.(map[string]any)
		key, one := newestIn(record)
		if one == nil {
			return false
		}
		at := path + "[" + strconv.Itoa(i) + "]." + key + "[0]"
		pc := Piece{Kind: KindText, Title: recordTitle(record, list), Path: join(at, "value")}
		if _, isNumber := one["value"].(float64); isNumber {
			pc.Kind = KindNumber
		}
		if k := slices.IndexFunc(timeKeys, func(k string) bool { text, _ := one[k].(string); return text != "" }); k >= 0 {
			pc.Time = join(at, timeKeys[k])
		}
		if !c.reads(pc.Path) {
			return false
		}
		pieces = append(pieces, pc)
	}
	c.values = slices.DeleteFunc(c.values, func(pc Piece) bool { return pc.Path == "status" }) // "ok" beside a reading says nothing more
	for _, pc := range pieces {
		c.add(pc)
	}
	return true
}

// newestIn is the one reading that a record wraps and the key of its list, or nil: its only list, of one object with a plain value.
func newestIn(record map[string]any) (key string, one map[string]any) {
	for _, k := range slices.Sorted(maps.Keys(record)) {
		if plain(record[k]) {
			continue
		}
		list, _ := record[k].([]any)
		if key != "" || len(list) != 1 {
			return "", nil
		}
		key = k
		one, _ = list[0].(map[string]any)
	}
	if v, has := one["value"]; !has || v == nil || !plain(v) {
		return "", nil
	}
	return key, one
}

// recordTitle calls a record by what it measures; by all its texts where another of the list measures the same or nothing says what it measures.
func recordTitle(record map[string]any, list []any) string {
	measure := measureOf(record)
	alike := 0
	for _, it := range list {
		if other, _ := it.(map[string]any); measureOf(other) == measure {
			alike++
		}
	}
	if measure == "" || alike > 1 {
		var texts []string
		for _, k := range slices.Sorted(maps.Keys(record)) {
			if text, ok := record[k].(string); ok && text != "" {
				texts = append(texts, text)
			}
		}
		measure = strings.Join(texts, " ")
	}
	name, _ := TitleOf(strings.NewReplacer("-", "_", " ", "_", ".", "_").Replace(measure))
	return cut(name, MaxTitleLen)
}

func measureOf(record map[string]any) string {
	for _, k := range measureKeys {
		if text, ok := record[k].(string); ok && text != "" {
			return text
		}
	}
	return ""
}
