package newsroom

import (
	"context"
	"testing"

	"llm-proxy-stacks/sdk"
)

type recordingModel struct{ got []stacksdk.ModelRequest }

func (m *recordingModel) Complete(_ context.Context, req stacksdk.ModelRequest) (stacksdk.ModelResponse, error) {
	m.got = append(m.got, req)
	return stacksdk.ModelResponse{Text: "{}"}, nil
}

// The stack's answers are parsed as one JSON object (a watch's analysis, an edition's stories), so the call says so and a local model is held to
// JSON (it answered the same question with 6,000 characters of explanation, or thought for the whole timeout, before). An adapter that is not
// asked to says nothing.
func TestModelAdapter_AsksForJSONOnlyWhenBuiltToAsk(t *testing.T) {
	inner := &recordingModel{}
	if _, err := (modelAdapter{m: inner, json: true}).Complete(context.Background(), "sys", "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := (modelAdapter{m: inner}).Complete(context.Background(), "sys", "user"); err != nil {
		t.Fatal(err)
	}
	if len(inner.got) != 2 || !inner.got[0].JSON || inner.got[1].JSON {
		t.Errorf("requests = %+v, want JSON set on the first only", inner.got)
	}
}

// A check or an edition the owner asked for says that they are waiting, so the core does not hold it back as it does the stack's own background work.
func TestModelAdapter_SaysWhenTheOwnerIsWaiting(t *testing.T) {
	inner := &recordingModel{}
	a := modelAdapter{m: inner}
	for _, ctx := range []context.Context{context.Background(), withOwnerWaiting(context.Background())} {
		if _, err := a.Complete(ctx, "sys", "user"); err != nil {
			t.Fatal(err)
		}
	}
	if inner.got[0].OwnerWaits || !inner.got[1].OwnerWaits {
		t.Errorf("requests = %+v, want OwnerWaits on the second only", inner.got)
	}
}
