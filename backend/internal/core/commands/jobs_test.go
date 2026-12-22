package commands

import (
	"context"
	"strings"
	"testing"
)

// The three job commands start the owner's message with a job: the run's build tools travel whole and the rest as stubs (ADR-0157).
func TestJobCommands_StartATurnWithTheirJob(t *testing.T) {
	r := New(Jobs()...)
	for name, job := range map[string]string{"script": "script", "panel": "panel", "widget": "widget", "create": "create"} {
		reply, handled := r.Execute(context.Background(), "/"+name+" show the garden temperature", Env{})
		if !handled || reply.Failed || reply.Turn == nil || reply.Turn.Job != job || reply.Turn.Message != "show the garden temperature" {
			t.Errorf("/%s: handled=%v reply=%+v", name, handled, reply)
		}
		if reply.Turn != nil && reply.Turn.Agent != "" {
			t.Errorf("/%s must not change the agent: %+v", name, reply.Turn)
		}
	}
}

func TestJobCommands_NeedARequest(t *testing.T) {
	r := New(Jobs()...)
	reply, handled := r.Execute(context.Background(), "/script", Env{})
	if !handled || !reply.Failed || reply.Turn != nil || !strings.Contains(reply.Text, "/script") {
		t.Fatalf("%+v", reply)
	}
}

func TestJobCommands_PreviewSaysWhatTheJobDoes(t *testing.T) {
	p, ok := New(Jobs()...).Preview(context.Background(), "/panel show disk use", Env{})
	if !ok || p.Error != "" || !strings.Contains(p.Text, "panel") {
		t.Fatalf("%+v", p)
	}
}

// /exit leaves the job the chat is in: the reply says so and tells the channel to stop sending it.
func TestExit_LeavesTheJob(t *testing.T) {
	reply, handled := New(Jobs()...).Execute(context.Background(), "/exit", Env{})
	if !handled || reply.Failed || !reply.JobOff || reply.Text == "" || reply.Turn != nil {
		t.Fatalf("%+v", reply)
	}
}
