package providers

import (
	"errors"
	"slices"
	"testing"

	"llm-proxy/models"
)

// llama-server obeys the last value of a repeated flag, so a model's own --host 0.0.0.0 used to open its server to the
// network whatever the owner had set as the model host.
func TestBuildLaunchArgs_TheAppsOwnFlagsCannotBeOverridden(t *testing.T) {
	cfg := models.ModelConfig{Path: "/m/a.gguf", Port: 9000, Args: []string{
		"--host", "0.0.0.0", "--ctx-size", "4096", "--port", "1", "-m", "/other.gguf", "--n-batch", "5", "--jinja", "--model"}}
	want := []string{"-m", "/m/a.gguf", "--host", "127.0.0.1", "--port", "9000", "--ctx-size", "4096", "--jinja"}
	if got := BuildLaunchArgs(cfg, ""); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCheckLaunchArgs(t *testing.T) {
	var bad *LaunchArgError
	if err := CheckLaunchArgs([]string{"--ctx-size", "1", "--host", "0.0.0.0"}); !errors.As(err, &bad) || bad.Flag != "--host" {
		t.Errorf("err = %v", err)
	}
	if err := CheckLaunchArgs([]string{"--ctx-size", "1", "-md", "/draft.gguf"}); err != nil {
		t.Errorf("err = %v", err)
	}
}

func TestWithDefaultArgs(t *testing.T) {
	old, now := []string{"--ctx-size", "4096"}, []string{"--ctx-size", "8192"}
	first := WithDefaultArgs(models.ModelConfig{Provider: "local"}, old)
	if !first.ArgsFromDefaults || !slices.Equal(first.Args, old) {
		t.Fatalf("a model without arguments takes the defaults: %+v", first)
	}
	if again := WithDefaultArgs(first, now); !slices.Equal(again.Args, now) {
		t.Errorf("a changed default must reach the model: %q", again.Args)
	}
	own := models.ModelConfig{Provider: "local", Args: []string{"--jinja"}}
	if got := WithDefaultArgs(own, now); got.ArgsFromDefaults || !slices.Equal(got.Args, own.Args) {
		t.Errorf("a model's own arguments stay: %+v", got)
	}
	if got := WithDefaultArgs(models.ModelConfig{Provider: "openai"}, now); got.ArgsFromDefaults || got.Args != nil {
		t.Errorf("a cloud model has none: %+v", got)
	}
}
