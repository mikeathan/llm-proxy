// Package modeltune says which settings a local model runs with and where each comes from, and finds better ones by measuring.
package modeltune

import (
	"slices"
	"strconv"
	"strings"

	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/models"
)

// Source is who decides a setting. The order of the constants is the order they win in.
type Source string

const (
	// FromApp is a value saved for the model here; the assistant sends it with each request.
	FromApp       Source = "app"
	FromArguments Source = "arguments"
	FromFile      Source = "file"
	FromServer    Source = "server"
)

// Value is one setting of a local model: what is in force, who decides it, and what every source says.
type Value struct {
	Setting string `json:"setting"`
	// InForce is empty when nobody sets it and the program did not say its default.
	InForce   string `json:"in_force"`
	Source    Source `json:"source"`
	App       string `json:"app,omitempty"`
	Arguments string `json:"arguments,omitempty"`
	File      string `json:"file,omitempty"`
	Default   string `json:"default,omitempty"`
	// MayShrink says llama-server may start with less than this, to fit the free memory.
	MayShrink bool `json:"may_shrink,omitempty"`
}

// setting is one row: the flags that set it, and the key of the model file behind it.
type setting struct {
	id      string
	flags   []string
	fileKey string
}

const (
	settingContext     = "context"
	settingLayers      = "gpu_layers"
	settingTemperature = "temperature"
	temperatureKey     = "temp" // of the model file
	fromModel          = "0"    // the context size that asks for the model's own
)

// settings are what a model file can say for itself, plus the GPU layers that go with the context. llama.cpp applies a
// general.sampling.* key unless its flag is given (common_init_sampler_from_model; checked in build 12984).
var settings = []setting{
	{settingContext, contextFlags, ""},
	{settingLayers, layerFlags, ""},
	{settingTemperature, temperatureFlags, temperatureKey},
	{"top_k", []string{"--top-k"}, "top_k"},
	{"top_p", []string{"--top-p"}, "top_p"},
	{"min_p", []string{"--min-p"}, "min_p"},
	{"repeat_penalty", []string{"--repeat-penalty"}, "penalty_repeat"},
	{"repeat_last_n", []string{"--repeat-last-n"}, "penalty_last_n"},
	{"xtc_probability", []string{"--xtc-probability"}, "xtc_probability"},
	{"xtc_threshold", []string{"--xtc-threshold"}, "xtc_threshold"},
	{"mirostat", []string{"--mirostat"}, "mirostat"},
	{"mirostat_lr", []string{"--mirostat-lr"}, "mirostat_eta"},
	{"mirostat_ent", []string{"--mirostat-ent"}, "mirostat_tau"},
	{"samplers", []string{"--samplers", "--sampler-seq", "--sampling-seq"}, "sequence"},
}

// InForce lists the settings of a model with what decides each: the app's value, then the launch argument, then the
// model file, then the program's default. options are the installed llama-server's; without them no default is known.
func InForce(cfg models.ModelConfig, file models.ModelFileValues, options []providers.LlamaOption) []Value {
	out := make([]Value, 0, len(settings))
	for _, s := range settings {
		v := Value{Setting: s.id, Arguments: argValue(cfg.Args, s.flags), File: file.Sampling[s.fileKey], Default: defaultOf(options, s.flags)}
		switch s.id {
		case settingContext:
			v = contextValue(v, file, argValue(cfg.Args, fitFlags) != "off")
		case settingTemperature:
			if cfg.Temperature > 0 {
				v.App = strconv.FormatFloat(cfg.Temperature, 'g', -1, 64)
			}
		}
		v.decide()
		v.MayShrink = v.MayShrink && v.Source == FromFile
		out = append(out, v)
	}
	return out
}

// contextValue fills in what is particular to the context: 0 means the model's own, in the arguments and as the default.
func contextValue(v Value, file models.ModelFileValues, fits bool) Value {
	if file.ContextLength > 0 {
		v.File = strconv.Itoa(file.ContextLength)
	}
	if v.Arguments == fromModel {
		v.Arguments = ""
	}
	if v.Default == fromModel {
		v.Default = ""
	}
	v.MayShrink = fits
	return v
}

func (v *Value) decide() {
	for _, c := range []struct {
		value string
		from  Source
	}{{v.App, FromApp}, {v.Arguments, FromArguments}, {v.File, FromFile}} {
		if c.value != "" {
			v.InForce, v.Source = c.value, c.from
			return
		}
	}
	v.InForce, v.Source = v.Default, FromServer
}

// argValue is what the arguments set for any of the flags: the last one, as llama-server reads them. Empty when unset.
func argValue(args, flags []string) string {
	if i := lastFlag(args, flags); i >= 0 {
		return args[i+1]
	}
	return ""
}

// lastFlag is where the last of the flags that has a value stands, or -1.
func lastFlag(args, flags []string) int {
	for i := len(args) - 2; i >= 0; i-- {
		if slices.Contains(flags, args[i]) {
			return i
		}
	}
	return -1
}

func defaultOf(options []providers.LlamaOption, flags []string) string {
	for _, o := range options {
		if slices.ContainsFunc(o.Flags, func(f string) bool { return slices.Contains(flags, f) }) {
			value, _, _ := strings.Cut(o.Default, ", ") // "40, 0 = disabled"
			return value
		}
	}
	return ""
}
