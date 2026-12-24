package modeltune

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"llm-proxy/models"
)

const (
	// speedQuestions is the version of the speed questions: raise it when their text, their lengths or answerTokens change.
	speedQuestions = 2
	// answerTokens is how much is written to each question: about as long as the reading takes, so that neither decides alone.
	answerTokens = 256
	readyPoll    = 500 * time.Millisecond
	maxReply     = 8 << 20
	maxErrorText = 300
)

// requests end the questions, one each. The answers to them are ordinary ones, because drafting guesses a text that repeats itself far better.
var requests = []string{
	"Forget the text above. Write a long letter to a friend about moving to a town by the sea: the house, the neighbours, the weather and what you miss.",
	"Forget the text above. Write a Python program that reads a file of bank payments, groups them by month and shop, and prints a table. Then explain how it works.",
}

var errExited = errors.New("the server stopped")

// refusal is an answer of the server that is not a success.
type refusal struct {
	path string
	code int
	text string
}

func (r *refusal) Error() string { return fmt.Sprintf("%s answered %d: %s", r.path, r.code, r.text) }

// probe asks one llama-server how fast it is. It talks to a trial server on this computer only.
type probe struct {
	base string
	http *http.Client
	poll time.Duration
}

// ready returns when the model has loaded; exited is closed when the server is gone.
func (p probe) ready(ctx context.Context, exited <-chan struct{}) error {
	tick := time.NewTicker(p.poll)
	defer tick.Stop()
	for {
		if p.call(ctx, http.MethodGet, "/health", nil, nil) == nil {
			return nil
		}
		select {
		case <-tick.C:
		case <-exited:
			return errExited
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// context is the context the server really serves, 0 when it does not say.
func (p probe) context(ctx context.Context) int {
	var props struct {
		Settings struct {
			Context int `json:"n_ctx"`
		} `json:"default_generation_settings"`
	}
	if p.call(ctx, http.MethodGet, "/props", nil, &props) != nil {
		return 0
	}
	return props.Settings.Context
}

// measure asks one question of each length. Nothing is read from the cache and the answer always has the same length,
// so every set of arguments does the same work. temperature is the one the app sends, 0 for none.
func (p probe) measure(ctx context.Context, lengths []int, temperature float64) ([]models.TunePoint, error) {
	text, err := p.tokens(ctx, sampleText(lengths))
	if err != nil {
		return nil, err
	}
	points := make([]models.TunePoint, 0, len(lengths))
	for i, n := range lengths {
		request, err := p.request(ctx, requests[i%len(requests)])
		if err != nil {
			return nil, err
		}
		request = request[max(0, len(request)-n):]
		before := text[:min(n-len(request), len(text))]
		point, err := p.ask(ctx, slices.Concat(before, request), temperature)
		if err != nil {
			return nil, err
		}
		points = append(points, point)
	}
	return points, nil
}

// request is the tokens of what a chat would send for these words, up to where the answer begins.
func (p probe) request(ctx context.Context, words string) ([]int, error) {
	var chat struct {
		Prompt string `json:"prompt"`
	}
	if err := p.call(ctx, http.MethodPost, "/apply-template", map[string]any{"messages": asks(words)}, &chat); err != nil {
		return nil, err
	}
	return p.tokens(ctx, chat.Prompt)
}

func (p probe) tokens(ctx context.Context, content string) ([]int, error) {
	var text struct {
		Tokens []int `json:"tokens"`
	}
	err := p.call(ctx, http.MethodPost, "/tokenize", map[string]any{"content": content}, &text)
	return text.Tokens, err
}

func (p probe) ask(ctx context.Context, prompt []int, temperature float64) (models.TunePoint, error) {
	var answer struct {
		Timings struct {
			PromptN     int     `json:"prompt_n"`
			PromptMS    float64 `json:"prompt_ms"`
			PredictedN  int     `json:"predicted_n"`
			PredictedMS float64 `json:"predicted_ms"`
		} `json:"timings"`
	}
	question := map[string]any{"prompt": prompt, "n_predict": answerTokens, "cache_prompt": false, "ignore_eos": true}
	if temperature > 0 {
		question["temperature"] = temperature
	}
	if err := p.call(ctx, http.MethodPost, "/completion", question, &answer); err != nil {
		return models.TunePoint{}, err
	}
	t := answer.Timings
	if t.PromptMS <= 0 || t.PredictedMS <= 0 {
		return models.TunePoint{}, errors.New("the server gave no timings")
	}
	return models.TunePoint{
		PromptTokens:   t.PromptN,
		ReadPerSecond:  float64(t.PromptN) / t.PromptMS * 1000,
		WritePerSecond: float64(t.PredictedN) / t.PredictedMS * 1000,
		Seconds:        (t.PromptMS + t.PredictedMS) / 1000,
	}, nil
}

// sampleText is plain text of at least as many tokens as the longest length: every word is one token or more.
func sampleText(lengths []int) string {
	longest := 0
	for _, n := range lengths {
		longest = max(longest, n)
	}
	var b strings.Builder
	for i := 0; i*10 < longest; i++ {
		fmt.Fprintf(&b, "On day %d the keeper wrote down wind and tide. ", i)
	}
	return b.String()
}

func (p probe) call(ctx context.Context, method, path string, body, into any) error {
	var send io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode the question: %w", err)
		}
		send = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base+path, send)
	if err != nil {
		return fmt.Errorf("ask %s: %w", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.http.Do(req)
	if err != nil {
		return fmt.Errorf("ask %s: %w", path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxReply))
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		return &refusal{path, resp.StatusCode, strings.TrimSpace(string(raw[:min(len(raw), maxErrorText)]))}
	}
	if into == nil {
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}
