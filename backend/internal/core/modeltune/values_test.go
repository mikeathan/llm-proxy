package modeltune_test

import (
	"testing"

	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/modeltune"
	"llm-proxy/models"
)

func option(def string, flags ...string) providers.LlamaOption {
	return providers.LlamaOption{Flags: flags, Default: def}
}

func TestInForce(t *testing.T) {
	file := models.ModelFileValues{ContextLength: 262144, Sampling: map[string]string{"temp": "1", "top_k": "20", "penalty_repeat": "1.05"}}
	options := []providers.LlamaOption{
		option("0.80", "--temp", "--temperature"), option("40, 0 = disabled", "--top-k"), option("0.05", "--min-p"),
		option("0, 0 = loaded from model", "-c", "--ctx-size"), option("auto", "-ngl", "--gpu-layers", "--n-gpu-layers"),
	}
	cases := []struct {
		name    string
		cfg     models.ModelConfig
		setting string
		want    modeltune.Value
	}{
		{"the file's value holds when nothing else is set", models.ModelConfig{}, "top_k",
			modeltune.Value{InForce: "20", Source: modeltune.FromFile, File: "20", Default: "40"}},
		{"an argument beats the file", models.ModelConfig{Args: []string{"--top-k", "64"}}, "top_k",
			modeltune.Value{InForce: "64", Source: modeltune.FromArguments, File: "20", Arguments: "64", Default: "40"}},
		{"the last of a repeated argument counts", models.ModelConfig{Args: []string{"--top-k", "64", "--top-k", "10"}}, "top_k",
			modeltune.Value{InForce: "10", Source: modeltune.FromArguments, File: "20", Arguments: "10", Default: "40"}},
		{"the app's temperature beats the argument", models.ModelConfig{Temperature: 0.7, Args: []string{"--temperature", "0.2"}}, "temperature",
			modeltune.Value{InForce: "0.7", Source: modeltune.FromApp, File: "1", Arguments: "0.2", App: "0.7", Default: "0.80"}},
		{"the program's default is left when nobody says", models.ModelConfig{}, "min_p",
			modeltune.Value{InForce: "0.05", Source: modeltune.FromServer, Default: "0.05"}},
		{"a program that lists no option still has the source", models.ModelConfig{}, "mirostat",
			modeltune.Value{Source: modeltune.FromServer}},
		{"the context is the model's own and may be lowered", models.ModelConfig{}, "context",
			modeltune.Value{InForce: "262144", Source: modeltune.FromFile, File: "262144", MayShrink: true}},
		{"a context of 0 asks for the model's own", models.ModelConfig{Args: []string{"-c", "0"}}, "context",
			modeltune.Value{InForce: "262144", Source: modeltune.FromFile, File: "262144", MayShrink: true}},
		{"a set context is kept", models.ModelConfig{Args: []string{"--ctx-size", "8192"}}, "context",
			modeltune.Value{InForce: "8192", Source: modeltune.FromArguments, File: "262144", Arguments: "8192"}},
		{"without fitting the context stays", models.ModelConfig{Args: []string{"--fit", "off"}}, "context",
			modeltune.Value{InForce: "262144", Source: modeltune.FromFile, File: "262144"}},
		{"a negative value is a value", models.ModelConfig{Args: []string{"-ngl", "-1"}}, "gpu_layers",
			modeltune.Value{InForce: "-1", Source: modeltune.FromArguments, Arguments: "-1", Default: "auto"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.want.Setting = c.setting
			for _, v := range modeltune.InForce(c.cfg, file, options) {
				if v.Setting == c.setting {
					if v != c.want {
						t.Fatalf("got  %+v\nwant %+v", v, c.want)
					}
					return
				}
			}
			t.Fatalf("%s is not listed", c.setting)
		})
	}
}
