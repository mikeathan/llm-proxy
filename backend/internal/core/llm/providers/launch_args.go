package providers

import (
	"fmt"
	"slices"
	"strings"

	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

// managedFlags are the llama-server flags this app sets itself, with where the owner sets each. llama-server obeys the
// last value of a repeated flag, so one of these among a model's own arguments would move the server to another address
// (every network, with --host 0.0.0.0) or load another file, while the app goes on using what it asked for.
var managedFlags = map[string]string{
	"-m":      "the model's file",
	"--model": "the model's file",
	"--host":  "Model host IP under Models → Engine",
	"--port":  "the model's port",
}

// droppedFlags once worked and now stop llama-server; saved arguments may still hold them.
var droppedFlags = []string{"--n-batch"}

// LaunchArgError names an argument that cannot be saved for a local model.
type LaunchArgError struct{ Flag, SetBy string }

func (e *LaunchArgError) Error() string {
	return fmt.Sprintf("remove %s from the arguments: it is set from %s", e.Flag, e.SetBy)
}

// CheckLaunchArgs refuses arguments that would fight with what the app sets itself.
func CheckLaunchArgs(args []string) error {
	for _, arg := range args {
		if by, ok := managedFlags[arg]; ok {
			return &LaunchArgError{Flag: arg, SetBy: by}
		}
	}
	return nil
}

// SanitizeArgs leaves out, with their values, the flags that must not reach llama-server. Saving refuses the managed
// ones; this also covers a registry written by hand or by an older version.
func SanitizeArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		_, managed := managedFlags[args[i]]
		if !managed && !slices.Contains(droppedFlags, args[i]) {
			out = append(out, args[i])
			continue
		}
		logging.Warn("left a flag out of a local model's launch", "flag", args[i])
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
		}
	}
	return out
}

// WithDefaultArgs gives a local model that has no arguments of its own the engine's default ones, and marks them as
// such, so they follow a later change of the defaults and are never saved as the model's own.
func WithDefaultArgs(cfg models.ModelConfig, defaults []string) models.ModelConfig {
	if cfg.Provider != "" && cfg.Provider != localProvider {
		return cfg
	}
	if len(cfg.Args) == 0 || cfg.ArgsFromDefaults {
		cfg.Args = slices.Clone(defaults)
		cfg.ArgsFromDefaults = true
	}
	return cfg
}
