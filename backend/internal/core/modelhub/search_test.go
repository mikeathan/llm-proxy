package modelhub

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
)

const gb = 1_000_000_000

// thisComputer is a 16 GB graphics card and 48 GB of main memory.
var thisComputer = Memory{GPUBytes: 17_179_869_184, SharedBytes: 59_917_393_510}

func TestQuery_AsksTheHubInItsOwnWords(t *testing.T) {
	limits := thisComputer.Limits()
	cases := []struct {
		name  string
		ask   Query
		key   string
		wants []string
	}{
		{"chat is a second filter beside the format", Query{Kind: KindChat}, "filter", []string{"gguf", "conversational"}},
		{"another kind is a pipeline tag", Query{Kind: KindImage}, "pipeline_tag", []string{"text-to-image"}},
		{"an unknown kind sets nothing", Query{Kind: "x&y"}, "pipeline_tag", nil},
		{"a band has both ends", Query{Size: SizeMedium}, "num_parameters", []string{"min:4000000000,max:15000000000"}},
		{"the largest has no end", Query{Size: SizeHuge}, "num_parameters", []string{"min:40000000000"}},
		{"what the GPU holds", Query{Size: SizeGPU, Memory: thisComputer}, "num_parameters", []string{fmt.Sprintf("min:0,max:%d", limits.GPUParameters)}},
		{"a computer not known sets nothing", Query{Size: SizeGPU}, "num_parameters", nil},
		{"an unknown size sets nothing", Query{Size: "9,max:1"}, "num_parameters", nil},
		{"a pasted link is not filtered by kind", Query{Words: "hf.co/a/b", Kind: KindImage, Size: SizeSmall, Open: true}, "pipeline_tag", nil},
		{"a pasted link is not filtered by size", Query{Words: "hf.co/a/b", Kind: KindImage, Size: SizeSmall, Open: true}, "num_parameters", nil},
		{"a pasted link is not filtered by terms", Query{Words: "hf.co/a/b", Kind: KindImage, Size: SizeSmall, Open: true}, "gated", nil},
	}
	for _, c := range cases {
		var v url.Values = c.ask.plain().values()
		if !slices.Equal(v[c.key], c.wants) {
			t.Errorf("%s: %s = %q, want %q", c.name, c.key, v[c.key], c.wants)
		}
	}
}

func TestMemory_LimitsAgreeWithFit(t *testing.T) {
	limits := thisComputer.Limits()
	if fit := thisComputer.Fit(aboutBytes(limits.GPUParameters)); fit != FitGPU {
		t.Errorf("the largest for the GPU is judged %q", fit)
	}
	if fit := thisComputer.Fit(aboutBytes(limits.GPUParameters + gb)); fit != FitShared {
		t.Errorf("one just larger is judged %q", fit)
	}
	if fit := thisComputer.Fit(aboutBytes(limits.SharedParameters + gb)); fit != FitTooBig {
		t.Errorf("one larger than the computer is judged %q", fit)
	}
	if got := (Memory{}).Limits(); got != (Limits{}) {
		t.Errorf("limits of a computer not known = %+v", got)
	}
}

func TestCatalog_SearchJudgesEachModel(t *testing.T) {
	c := catalogOn(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", fmt.Sprintf(`<http://%s/api/models?cursor=x>; rel="next"`, r.Host))
		fmt.Fprint(w, `[
			{"id":"a/whole","pipeline_tag":"image-text-to-text","gguf":{"total":9000000000,"context_length":262144,"chat_template":"{% if tools %}<think>"}},
			{"id":"a/part","pipeline_tag":"image-text-to-text","gguf":{"total":26817024}},
			{"id":"a/untagged","tags":["conversational"],"gguf":{"total":27000000000,"context_length":4096,"chat_template":[{"name":"default","template":"hi"}]}},
			{"id":"a/hears","pipeline_tag":"automatic-speech-recognition","tags":["conversational"],"gguf":{"total":2038078608}},
			{"id":"a/paints","pipeline_tag":"text-to-image","gguf":{"total":7115124736}}]`)
	})
	search := func(q Query) (map[string]Repo, bool) {
		t.Helper()
		q.Memory = thisComputer
		found, err := c.Search(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]Repo{}
		for _, r := range found.Models {
			out[r.ID] = r
		}
		return out, found.More
	}

	all, more := search(Query{})
	if !more {
		t.Error("the hub names a next page, so there is more")
	}
	if r := all["a/whole"]; r.Kind != KindVision || r.Fit != FitGPU || !r.Tools || !r.Thinking || r.AboutBytes != 5_400_000_000 {
		t.Errorf("a whole model = %+v", r)
	}
	if r := all["a/part"]; r.Parameters != 0 || r.Fit != FitUnknown || r.AboutBytes != 0 {
		t.Errorf("the size of a helper file was taken for the model's: %+v", r)
	}
	if r := all["a/untagged"]; r.Kind != KindChat || r.Fit != FitShared || r.Tools || r.Thinking {
		t.Errorf("a chat model without a pipeline tag = %+v", r)
	}
	if r := all["a/paints"]; r.Kind != KindImage || r.Parameters == 0 || r.Fit != FitUnknown {
		t.Errorf("a picture model is not judged for llama-server: %+v", r)
	}

	chat, _ := search(Query{Kind: KindChat})
	if _, ok := chat["a/hears"]; ok || len(chat) != 3 {
		t.Errorf("chat models = %v, want no speech recognition", chat)
	}
	sized, _ := search(Query{Size: SizeSmall})
	if _, ok := sized["a/part"]; ok {
		t.Error("a model of unknown size was listed under a size")
	}
	if _, more := search(Query{Limit: maxResults}); more {
		t.Error("no more is offered at the most that is ever asked for")
	}
}
