package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Limits of one model call.
const (
	chatPath         = "/v1/chat/completions"
	maxReplyTokens   = 8000 // a reasoning model spends part of this thinking
	maxResponseBytes = 4 << 20
	maxErrorText     = 300
	callTimeout      = 4 * time.Minute
	maxAttempts      = 3
	retryBackoff     = 2 * time.Second
	// A local model that is not loaded answers 202 {"status":"starting"} until it is up: wait for it, about three minutes at most.
	maxStartWaits = 36
	startWait     = 5 * time.Second
)

// Client calls a model through the service's OpenAI-compatible endpoint with the owner's token.
type Client struct {
	BaseURL     string
	Token       string
	Model       string
	Temperature float64
	// MaxTokens is the most the model may write in one reply; zero means maxReplyTokens.
	MaxTokens int
	HTTP      *http.Client
	// Sleep waits between attempts; nil means time.Sleep.
	Sleep func(time.Duration)
}

// Reply is one answer and what it cost.
type Reply struct {
	Text             string
	PromptTokens     int
	CompletionTokens int
	Duration         time.Duration
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// transientError is a failure worth another attempt: a transport error, a 429 or a 5xx. starting marks a model still loading.
type transientError struct {
	err      error
	starting bool
}

func (e transientError) Error() string { return e.err.Error() }
func (e transientError) Unwrap() error { return e.err }

// Complete sends the two messages and returns the model's reply. A transient failure is tried again with a growing wait; any other
// failure is returned at once. The token appears in no error text.
func (c Client) Complete(ctx context.Context, system, user string) (Reply, error) {
	var lastErr error
	failures, starts := 0, 0
	for {
		reply, err := c.once(ctx, system, user)
		if err == nil {
			return reply, nil
		}
		lastErr = err
		var transient transientError
		if !errors.As(err, &transient) {
			break
		}
		if transient.starting {
			if starts++; starts > maxStartWaits {
				break
			}
			c.sleep(startWait)
			continue
		}
		if failures++; failures >= maxAttempts {
			break
		}
		c.sleep(time.Duration(failures) * retryBackoff)
	}
	return Reply{}, lastErr
}

func (c Client) replyTokens() int {
	if c.MaxTokens > 0 {
		return c.MaxTokens
	}
	return maxReplyTokens
}

func (c Client) sleep(d time.Duration) {
	if c.Sleep != nil {
		c.Sleep(d)
		return
	}
	time.Sleep(d)
}

func (c Client) once(ctx context.Context, system, user string) (Reply, error) {
	body, err := json.Marshal(chatRequest{
		Model:       c.Model,
		Messages:    []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: user}},
		Temperature: c.Temperature,
		MaxTokens:   c.replyTokens(),
	})
	if err != nil {
		return Reply{}, fmt.Errorf("encode the request: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+chatPath, bytes.NewReader(body))
	if err != nil {
		return Reply{}, fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	started := time.Now()
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Reply{}, transientError{err: fmt.Errorf("call the model: %w", redact(err, c.Token))}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return Reply{}, transientError{err: fmt.Errorf("read the reply: %w", err)}
	}
	return parseResponse(resp.StatusCode, raw, time.Since(started))
}

// redact keeps the token out of an error that quotes the request.
func redact(err error, token string) error {
	if token == "" {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), token, "<token>"))
}

func parseResponse(status int, raw []byte, took time.Duration) (Reply, error) {
	if status != http.StatusOK {
		err := fmt.Errorf("the service answered %d: %s", status, clip(string(raw), maxErrorText))
		if status == http.StatusAccepted {
			return Reply{}, transientError{err: err, starting: true}
		}
		if status == http.StatusTooManyRequests || status >= http.StatusInternalServerError {
			return Reply{}, transientError{err: err}
		}
		return Reply{}, err
	}
	var r chatResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return Reply{}, fmt.Errorf("parse the reply: %w", err)
	}
	if len(r.Choices) == 0 {
		return Reply{}, errors.New("the reply has no choices")
	}
	return Reply{Text: r.Choices[0].Message.Content, PromptTokens: r.Usage.PromptTokens, CompletionTokens: r.Usage.CompletionTokens, Duration: took}, nil
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "..."
}
