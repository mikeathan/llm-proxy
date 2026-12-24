package modeltune

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"llm-proxy/models"
)

const (
	bytesPerMB = 1 << 20
	// leastContext is the shortest context worth suggesting, llama-server's own lowest when it fits a model (--fit-ctx).
	leastContext = 4096
	// roomPatience is how long the memory of a server that has just exited may take to show as free.
	roomPatience = 15 * time.Second
	roomPoll     = time.Second
	// roomSettle is longer than a reading of the main memory is kept, so none from before the last server's exit is used. The card is read afresh.
	roomSettle = 3 * time.Second
	// lengthSlack is what a question needs beside its text and its answer.
	lengthSlack = 64
)

// chatLengths are the questions of a measurement: a first message and a long chat. They are short enough for a quick tune to load the model
// about eight times, and the longer one is more than the largest micro batch.
var chatLengths = []int{512, 4096}

// Files reads model files.
type Files interface {
	FileValues(ctx context.Context, path string) (models.ModelFileValues, error)
	EstimateMemory(ctx context.Context, path string, shape models.LaunchShape) (int64, error)
}

// fitter answers whether a model fits the memory that is free now.
type fitter struct {
	files Files
	// room is how many bytes a model may take now, with a reserve for everything else already taken off.
	room func() (int64, error)
	path string
	file models.ModelFileValues
	poll time.Duration
	wait time.Duration
	// settle is how long to wait before the first look.
	settle time.Duration
}

// contextOf is the context these arguments ask for: the model's own when they set none.
func (f fitter) contextOf(args []string) int {
	if n := argNumber(args, contextFlags); n > 0 {
		return n
	}
	return f.file.ContextLength
}

// need is what the model takes with these arguments, and the files they add to it (a draft model, a projector).
func (f fitter) need(ctx context.Context, args []string) (int64, error) {
	shape := models.LaunchShape{
		Context: f.contextOf(args), Batch: argNumber(args, batchFlags), MicroBatch: argNumber(args, microBatchFlags),
		CacheKeys: argValue(args, cacheKeyFlags), CacheValues: argValue(args, cacheValueFlags),
		NoFlashAttention: argValue(args, flashFlags) == "off",
	}
	total, err := f.files.EstimateMemory(ctx, f.path, shape)
	if err != nil {
		return 0, err
	}
	for _, arg := range args {
		if !strings.EqualFold(filepath.Ext(arg), ".gguf") {
			continue
		}
		if _, err := os.Stat(arg); err != nil {
			continue // llama-server will say so itself
		}
		more, err := f.files.EstimateMemory(ctx, arg, shape)
		if err != nil {
			return 0, err
		}
		total += more
	}
	return total, nil
}

// check reports what the arguments need and what is free; it looks again for a while when they do not fit, because a
// server that has just exited may still hold its memory.
func (f fitter) check(ctx context.Context, args []string) (need, room int64, err error) {
	if need, err = f.need(ctx, args); err != nil {
		return 0, 0, err
	}
	if err = sleep(ctx, f.settle); err != nil {
		return 0, 0, err
	}
	for waited := time.Duration(0); ; waited += f.poll {
		if room, err = f.room(); err != nil || need <= room || waited >= f.wait {
			return need, room, err
		}
		if err = sleep(ctx, f.poll); err != nil {
			return 0, 0, err
		}
	}
}

// longestContext is the longest of the model's own context, its half, its quarter and so on that fits; 0 when none does.
func (f fitter) longestContext(ctx context.Context, args []string, room int64) (int, error) {
	for n := f.file.ContextLength; n >= leastContext; n /= 2 {
		need, err := f.need(ctx, withArg(args, contextFlags, strconv.Itoa(n)))
		if err != nil {
			return 0, err
		}
		if need <= room {
			return n, nil
		}
	}
	return 0, nil
}

// lengthsFor are the questions that go into a context, which llama-server divides between its slots.
func lengthsFor(contextLength int, args []string) []int {
	each := contextLength / max(1, argNumber(args, parallelFlags))
	var out []int
	for _, n := range chatLengths {
		if n+answerTokens+lengthSlack <= each {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		out = []int{max(1, each/2-lengthSlack)}
	}
	return out
}

func argNumber(args, flags []string) int {
	n, err := strconv.Atoi(argValue(args, flags))
	if err != nil {
		return 0
	}
	return n
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
