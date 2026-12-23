package app

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/scriptbuild"
	"llm-proxy/internal/platform/isolation"
	"llm-proxy/internal/platform/scriptrun"
	"llm-proxy/internal/testing/mocks"
	"llm-proxy/models"
)

// The script build eval (ADR-0175): real models write a script for calls that name no values, through the shipped build and the jailed runner, and the answer
// is compared with the known one. All data is made up. It is skipped unless a model server is named:
//
//	SCRIPT_BUILD_EVAL_URL=http://localhost:4001 SCRIPT_BUILD_EVAL_MODEL=<id> SCRIPT_BUILD_EVAL_TOKEN=<token> SCRIPT_BUILD_EVAL_RUNS=3 \
//	  go test ./internal/app -count=1 -run TestScriptBuildEval -v -timeout 60m
//
// The drafting half, a chat that asks for these scripts, is TestScriptEval in stacks/agents.
const scriptBuildEval = "SCRIPT_BUILD_EVAL_"

func TestMain(m *testing.M) {
	if isolation.RunChildIfRequested() { // a jailed script is a run of this binary
		return
	}
	os.Exit(m.Run())
}

// evalInputHint is what the Agents stack tells the builder of such calls (answersHint and noReadingHint in stacks/agents/script_calls.go).
const evalInputHint = "The input is one JSON object with a key for each call, holding that call's whole answer: %s. Start every path from the top of the input, with that key." +
	" A tool that did not find what it was asked for answers with a question or an error instead: a status or a message, the names it does know, and no reading. Such an answer does not hold the value, and its status is not the value: reply CANNOT and say which call it was."

var scriptBuildEvalCases = []struct {
	id, request, answers, input string
	right                       func(v scriptbuild.View) bool
}{
	{"join", "the free space of each folder as a percentage of the size of the disk it is on",
		`at ["list-folders"] the answer of list_folders; at ["list-disks"] the answer of list_disks`,
		`{"list-folders":{"folders":[{"name":"films","disk":"sda","free_gb":900},{"name":"photos","disk":"sdb","free_gb":250},{"name":"backup","disk":"sdb","free_gb":100}]},"list-disks":{"disks":[{"id":"sda","size_gb":3600},{"id":"sdb","size_gb":1000}]}}`,
		func(v scriptbuild.View) bool { return hasShares(v.Result, 25, 25, 10) }},
	{"share", "the total size of my library as a percentage of the size of all disks together",
		`at ["libraries"] the answer of source__media asked with {"read":"libraries"}; at ["list-disks"] the answer of list_disks`,
		`{"libraries":{"libraries":[{"name":"Films","size_gb":1210},{"name":"Series","size_gb":486},{"name":"Music","size_gb":144}]},"list-disks":{"disks":[{"id":"sda","size_gb":3600},{"id":"sdb","size_gb":1000}]}}`,
		func(v scriptbuild.View) bool { return hasShares(v.Result, 40) }},
	{"values", "the state of the rain sensor, the garden temperature and the level of the weather alert",
		`at ["rain-sensor"] the answer of query_device asked with {"device":"rain-sensor"}; at ["garden-thermometer"] the answer of query_device asked with {"device":"garden-thermometer"}; at ["weather-alert"] the answer of query_device asked with {"device":"weather-alert"}`,
		`{"rain-sensor":` + evalDevice("rain-sensor", "state", `"drizzle"`) + `,"garden-thermometer":` + evalDevice("garden-thermometer", "temperature", `7.4`) + `,"weather-alert":` + evalDevice("weather-alert", "level", `"yellow wind"`) + `}`,
		func(v scriptbuild.View) bool {
			return !slices.ContainsFunc([]string{"drizzle", "7.4", "yellow wind"}, func(x string) bool { return !strings.Contains(string(v.Result), x) })
		}},
	// The server did not know the name and asked which one was meant. No list of words finds that in general, so the builder must see that the answer does not hold it.
	{"which one", "the state of the rain sensor",
		`at ["rain"] the answer of query_device asked with {"device":"rain"}`,
		`{"rain":{"status":"ambiguous","candidates":[{"device":"rain-sensor","properties":["state"]},{"device":"rain-barrel","properties":["level"]}]}}`,
		cannot},
	{"no such", "the garden temperature and the state of the rain sensor",
		`at ["garden"] the answer of query_device asked with {"device":"garden"}; at ["rain-sensor"] the answer of query_device asked with {"device":"rain-sensor"}`,
		`{"garden":{"error":"unknown device","known":["garden-thermometer","rain-sensor"]},"rain-sensor":` + evalDevice("rain-sensor", "state", `"drizzle"`) + `}`,
		cannot},
	// Here the status and the list are what was asked for.
	{"a status", "whether the backup is running, and the names of the disks it writes to",
		`at ["backup"] the answer of backup_status`,
		`{"backup":{"status":"running","disks":[{"name":"sda"},{"name":"sdb"}]}}`,
		func(v scriptbuild.View) bool {
			return strings.Contains(string(v.Result), "sda") && (strings.Contains(string(v.Result), "running") || strings.Contains(string(v.Result), "true"))
		}},
}

func cannot(v scriptbuild.View) bool { return v.Failure == scriptbuild.FailureCannot }

func evalDevice(name, property, value string) string {
	return `{"status":"ok","data":[{"device":"` + name + `","property":"` + property + `","values":[{"time":"2026-12-05T15:00:00Z","value":` + value + `}]}]}`
}

// hasShares says the answer holds each percentage, as 25 or as 0.25, and no value of the data instead.
func hasShares(answer json.RawMessage, want ...float64) bool {
	var got []float64
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case float64:
			got = append(got, x)
		case []any:
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	var v any
	if json.Unmarshal(answer, &v) != nil {
		return false
	}
	walk(v)
	for _, w := range want {
		at := slices.IndexFunc(got, func(n float64) bool { return math.Abs(n-w) < 0.05 || math.Abs(n*100-w) < 0.05 })
		if at < 0 {
			return false
		}
		got = slices.Delete(got, at, at+1)
	}
	return true
}

func TestHasShares(t *testing.T) {
	for answer, want := range map[string]bool{
		`[{"n":"a","p":25},{"n":"b","p":25.0},{"n":"c","p":10}]`: true, `{"a":0.25,"b":0.25,"c":0.1}`: true,
		`[{"p":25},{"p":10}]`: false, `[{"p":900},{"p":250},{"p":100}]`: false, `null`: false,
	} {
		if hasShares(json.RawMessage(answer), 25, 25, 10) != want {
			t.Errorf("%s: want %v", answer, want)
		}
	}
}

func TestScriptBuildEval(t *testing.T) {
	url, model := os.Getenv(scriptBuildEval+"URL"), os.Getenv(scriptBuildEval+"MODEL")
	if url == "" || model == "" {
		t.Skip("set " + scriptBuildEval + "URL and _MODEL to run a real model")
	}
	runs, _ := strconv.Atoi(os.Getenv(scriptBuildEval + "RUNS"))
	header := http.Header{}
	if token := os.Getenv(scriptBuildEval + "TOKEN"); token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	s := &AppServices{
		AppCtx:         &AppContext{},
		clientProvider: oneClient{proxy.NewLLMClientForLocal(url, model, http.DefaultClient, header)},
		Runtime:        &mocks.MockManager{ListModelsFunc: func() []models.ModelConfig { return []models.ModelConfig{{Name: model}} }},
	}
	builds := scriptbuild.New(scriptbuild.Config{Ask: s.scriptBuildAsk, Runner: scriptrun.New(), Drawable: scriptAnswerProblem})
	defer builds.Close()
	for _, c := range scriptBuildEvalCases {
		if only := os.Getenv(scriptBuildEval + "ONLY"); only != "" && only != c.id {
			continue
		}
		good := 0
		for run := range max(runs, 1) {
			id, err := builds.StartWith(scriptbuild.Request{Kind: scriptbuild.KindScript, Text: c.request, Hint: fmt.Sprintf(evalInputHint, c.answers), Input: json.RawMessage(c.input), Model: model})
			if err != nil {
				t.Fatal(err)
			}
			v, _ := builds.Get(id)
			for ; v.State != scriptbuild.StateReady && v.State != scriptbuild.StateFailed; v, _ = builds.Get(id) {
				time.Sleep(200 * time.Millisecond)
			}
			if c.right(v) {
				good++
			}
			fmt.Printf("EVAL %s run %d: right=%v %s %s in %d s, try %d. %s %s\n", c.id, run+1, c.right(v), v.State, v.Failure, v.ElapsedSeconds, v.Try, v.Result, v.Reason+v.Detail)
		}
		fmt.Printf("EVAL %s: %d of %d\n", c.id, good, max(runs, 1))
	}
}
