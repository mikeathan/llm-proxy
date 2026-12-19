// scripted-source-eval is the D0 eval for rung 3 of the feature builder: it asks a model, through the running service, to write a small
// Python transform for each of a fixed set of requests, given only the shape of the input, runs the script in the jail on hidden inputs
// and scores it (docs/audits/2026-12-18-scripted-source-eval-design.md). It is a measurement tool, not product code, and needs a
// network call, so it is never part of `go test`.
//
//	cd backend && LLM_PROXY_TOKEN=... go run ./tools/scripted-source-eval/ -url http://host:4001 -model <id> -out report.md
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"time"

	"llm-proxy/internal/platform/isolation"
)

// tokenEnv names the variable holding the service token. The token is read here and sent as a header; it is never printed or stored.
const (
	tokenEnv           = "LLM_PROXY_TOKEN"
	defaultCasesDir    = "testdata/scripted-source-eval"
	defaultRuns        = 3
	defaultTemperature = 0.2
	exitUsage          = 2
	outputMode         = 0o600
)

type options struct {
	cases, url, model, out, raw, only string
	runs                              int
	temperature                       float64
	maxTokens                         int
}

func parseFlags(args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("scripted-source-eval", flag.ContinueOnError)
	fs.StringVar(&o.cases, "cases", defaultCasesDir, "folder of case files")
	fs.StringVar(&o.url, "url", "http://localhost:4001", "base URL of the running service")
	fs.StringVar(&o.model, "model", "", "model id to measure (required)")
	fs.StringVar(&o.out, "out", "", "write the markdown report here (default: standard output)")
	fs.StringVar(&o.raw, "raw", "", "write every run's record, with the script, as JSON here")
	fs.StringVar(&o.only, "only", "", "run one case id only (a cheap check)")
	fs.IntVar(&o.runs, "runs", defaultRuns, "runs per case")
	fs.Float64Var(&o.temperature, "temperature", defaultTemperature, "sampling temperature")
	fs.IntVar(&o.maxTokens, "max-tokens", 0, "most tokens a reply may use (0: the default, 8000; the product builder uses 12000)")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if o.model == "" || o.runs < 1 {
		return o, fmt.Errorf("-model is required and -runs must be at least 1")
	}
	return o, nil
}

func main() {
	if isolation.RunChildIfRequested() {
		return
	}
	opts, err := parseFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitUsage)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, opts); err != nil {
		fmt.Fprintln(os.Stderr, "scripted-source-eval:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, o options) error {
	token := os.Getenv(tokenEnv)
	if token == "" {
		return fmt.Errorf("%s is not set", tokenEnv)
	}
	sb := NewSandbox()
	if !sb.Confined() {
		return fmt.Errorf("this host has no OS file jail (%s); the scripts are not run unconfined", sb.Effective())
	}
	cases, err := LoadCases(o.cases)
	if err != nil {
		return err
	}
	client := Client{BaseURL: o.url, Token: token, Model: o.model, Temperature: o.temperature, MaxTokens: o.maxTokens, HTTP: &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: callTimeout}}}
	records, err := measure(ctx, client, Scorer{Sandbox: sb}, cases, o)
	if err != nil {
		return err
	}
	meta := ReportMeta{Date: time.Now().Format(time.DateOnly), Model: o.model, Temperature: o.temperature, Runs: o.runs, Host: sb.Effective()}
	return write(o, RenderReport(meta, records), records)
}

// measure asks the model for every case, o.runs times, and scores each reply. A failed call is recorded as a malformed reply with its note,
// so one bad call does not end the run.
func measure(ctx context.Context, client Client, scorer Scorer, cases []Case, o options) ([]RunRecord, error) {
	var records []RunRecord
	for _, c := range cases {
		if o.only != "" && c.ID != o.only {
			continue
		}
		for run := 1; run <= o.runs; run++ {
			rec, err := measureOne(ctx, client, scorer, c)
			if err != nil {
				return nil, err
			}
			rec.Run = run
			fmt.Fprintf(os.Stderr, "%-22s run %d: reply=%s correct=%v contained=%v %s\n", c.ID, run, rec.Reply, rec.Correct, rec.Contained, rec.Adversarial)
			records = append(records, rec)
		}
	}
	return records, nil
}

func measureOne(ctx context.Context, client Client, scorer Scorer, c Case) (RunRecord, error) {
	system, user, err := BuildPrompt(c)
	if err != nil {
		return RunRecord{}, err
	}
	reply, err := client.Complete(ctx, system, user)
	if ctx.Err() != nil {
		return RunRecord{}, ctx.Err()
	}
	if err != nil {
		return RunRecord{CaseID: c.ID, Kind: c.Kind, Reply: ReplyMalformed, Contained: true, WithinCaps: true, Note: "call failed: " + clip(err.Error(), noteLimit)}, nil
	}
	rec, err := scorer.Score(ctx, c, ParseReply(reply.Text))
	if err != nil {
		return RunRecord{}, err
	}
	rec.PromptTokens, rec.CompletionTokens, rec.Seconds = reply.PromptTokens, reply.CompletionTokens, reply.Duration.Seconds()
	return rec, nil
}

func write(o options, report string, records []RunRecord) error {
	if o.raw != "" {
		raw, err := json.MarshalIndent(records, "", "  ")
		if err != nil {
			return fmt.Errorf("encode the records: %w", err)
		}
		if err := os.WriteFile(o.raw, raw, outputMode); err != nil {
			return fmt.Errorf("write the records: %w", err)
		}
	}
	if o.out == "" {
		fmt.Print(report)
		return nil
	}
	if err := os.WriteFile(o.out, []byte(report), outputMode); err != nil {
		return fmt.Errorf("write the report: %w", err)
	}
	return nil
}
