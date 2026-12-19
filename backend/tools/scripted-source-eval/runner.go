package main

import (
	"context"

	"llm-proxy/internal/platform/scriptrun"
)

// RunResult is what one scripted run produced (the product runner's own type, so the eval measures the code a product would run).
type RunResult = scriptrun.Result

// Sandbox runs scripts through the product's runner (platform/scriptrun), whose caps, jail and refusal to start unconfined the eval
// therefore measures as they are.
type Sandbox struct {
	runner scriptrun.Runner
}

// NewSandbox selects the host's jail. It never allows an unconfined run: on a host with no confinement every Run is refused.
func NewSandbox() Sandbox { return Sandbox{runner: scriptrun.New()} }

// Effective reports what the host actually enforces, for the audit.
func (s Sandbox) Effective() string { return s.runner.Effective() }

// Confined says whether the host has an OS file jail at all.
func (s Sandbox) Confined() bool { return s.runner.Confined() }

// Run runs the script on the input in the jail and returns its stdout.
func (s Sandbox) Run(ctx context.Context, script string, input []byte) (RunResult, error) {
	return s.runner.Run(ctx, script, input)
}
