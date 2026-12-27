package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"llm-proxy/internal/core/runlane"
	"llm-proxy/internal/core/scriptbuild"
	"llm-proxy/internal/testing/mocks"
	"llm-proxy/models"
)

// With no model chosen (or no client at all) a build says so, in the build's own error, so the card can send the owner to the Models page.
func TestScriptBuildAskReportsNoModel(t *testing.T) {
	s := &AppServices{}
	if _, err := s.scriptBuildAsk(context.Background(), "system", "user"); !errors.Is(err, scriptbuild.ErrNoModel) {
		t.Fatalf("err = %v, want ErrNoModel", err)
	}
}

// conv_20261221214235: the chat ran on one local model and the build on the assistant's other one, so the first was unloaded for the build. The chat's
// model builds, on this computer or in the cloud; a chat that named none, or one that has left the catalogue, falls to the owner's assistant model.
func TestScriptBuildModel_IsTheChatsOwn(t *testing.T) {
	s := &AppServices{Runtime: &mocks.MockManager{ListModelsFunc: func() []models.ModelConfig { return []models.ModelConfig{{Name: "chat-model"}} }}}
	for name, want := range map[string]string{"chat-model": "chat-model", "": "", "gone": ""} {
		if got := s.scriptBuildModel(models.WithModelOverride(context.Background(), name)); got != want {
			t.Errorf("chat model %q: builds with %q, want %q", name, got, want)
		}
	}
}

var localBuild = runlane.Job{LaneKey: runlane.LaneLocal, Model: "m", Label: "Script build"}

func laneState(lane *runlane.Scheduler, key runlane.LaneKey) runlane.LaneState {
	for _, l := range lane.Snapshot().Lanes {
		if l.Lane == key {
			return l
		}
	}
	return runlane.LaneState{}
}

// A build on a cloud model is a run like any other: the cloud lane counts it and says which model and provider it is on, until it releases.
func TestACloudScriptBuildShowsInTheCloudLane(t *testing.T) {
	lane := buildTestLane(t, true)
	s := &AppServices{runLane: lane, Runtime: &mocks.MockManager{ListModelsFunc: func() []models.ModelConfig {
		return []models.ModelConfig{{Name: "big", Provider: "openrouter"}}
	}}}
	_, release, err := s.scriptBuildAdmit(models.WithModelOverride(context.Background(), "big"))
	if err != nil {
		t.Fatal(err)
	}
	got := laneState(lane, runlane.LaneCloud)
	if got.Running != 1 || got.Holders[0].Model != "big" || got.Holders[0].Label != "Script build · big (openrouter)" {
		t.Fatalf("cloud lane = %+v", got)
	}
	if local := laneState(lane, runlane.LaneLocal); local.Running != 0 {
		t.Fatalf("local lane = %+v", local)
	}
	release()
	deadline := time.Now().Add(2 * time.Second)
	for laneState(lane, runlane.LaneCloud).Running != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the cloud slot was not released")
		}
		time.Sleep(time.Millisecond)
	}
}

func buildTestLane(t *testing.T, preempt bool) *runlane.Scheduler {
	t.Helper()
	lane := runlane.New(runlane.Limits{Local: 1, Cloud: 1}, preempt)
	ctx, cancel := context.WithCancel(context.Background())
	lane.Start(ctx)
	t.Cleanup(func() { cancel(); _ = lane.Close(context.Background()) })
	return lane
}

// A build waits for the lane while a chat holds it, and starts when the chat is done (it never starts under a chat).
func TestAScriptBuildWaitsForAChatToFinish(t *testing.T) {
	lane := buildTestLane(t, true)
	_, release, err := lane.ClaimInteractive(context.Background(), runlane.LaneLocal, "ws", "m")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan error, 1)
	go func() {
		_, rel, err := admitLane(context.Background(), lane, localBuild)
		if err == nil {
			rel()
		}
		got <- err
	}()
	select {
	case <-got:
		t.Fatal("the build was admitted while a chat held the lane")
	case <-time.After(80 * time.Millisecond):
	}
	release()
	select {
	case err := <-got:
		if err != nil {
			t.Fatalf("after the chat finished: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the build was not admitted after the chat finished")
	}
}

// A chat that comes while a build holds the lane takes it back: the build's context ends, and the lane does not start it again.
func TestAChatTakesTheModelBackFromAScriptBuild(t *testing.T) {
	lane := buildTestLane(t, true)
	runCtx, release, err := admitLane(context.Background(), lane, localBuild)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	claimed := make(chan struct{})
	go func() {
		_, rel, err := lane.ClaimInteractive(context.Background(), runlane.LaneLocal, "ws", "m")
		if err == nil {
			rel()
		}
		close(claimed)
	}()
	select {
	case <-runCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the build was not stopped for the chat")
	}
	select {
	case <-claimed:
	case <-time.After(2 * time.Second):
		t.Fatal("the chat never got the lane")
	}
}

func TestACancelledWaitingScriptBuildLeavesTheLane(t *testing.T) {
	lane := buildTestLane(t, true)
	_, release, _ := lane.ClaimInteractive(context.Background(), runlane.LaneLocal, "ws", "m")
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, _, err := admitLane(ctx, lane, localBuild); done <- err }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	for _, l := range lane.Snapshot().Lanes {
		if l.Lane == runlane.LaneLocal && len(l.Queued) != 0 {
			t.Fatalf("the cancelled build is still queued: %+v", l.Queued)
		}
	}
}
