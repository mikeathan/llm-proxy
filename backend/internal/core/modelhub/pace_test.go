package modelhub

import (
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy/models"
)

func TestPace(t *testing.T) {
	now := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	var p pace
	if w := p.after(500, 1000, now); w != 500*time.Millisecond {
		t.Errorf("half a second's worth waits %v", w)
	}
	now = now.Add(500 * time.Millisecond)
	if w := p.after(1000, 1000, now); w != time.Second {
		t.Errorf("a second's worth waits %v", w)
	}
	// A slow stretch is not made up for by a burst.
	now = now.Add(time.Minute)
	if w := p.after(10, 1000, now); w != 0 {
		t.Errorf("behind the limit it waits %v", w)
	}
	if w := p.after(1000, 1000, now); w != time.Second {
		t.Errorf("after a slow stretch a second's worth waits %v", w)
	}
	if w := p.after(1<<30, 0, now); w != 0 {
		t.Errorf("without a limit it waits %v", w)
	}
	if w := p.after(1000, 2000, now); w != 500*time.Millisecond {
		t.Errorf("a new limit starts from now; waits %v", w)
	}
}

func TestDownloads_TheLimitHoldsAndLiftingItAppliesToTheRunningOne(t *testing.T) {
	big := make([]byte, 1<<20)
	r := newRig(t, map[string][]byte{"m.gguf": big})
	var limit atomic.Int64
	limit.Store(int64(len(big)) * 2) // half a second in all
	r.LimitTo(limit.Load)
	began := time.Now()
	d := r.start(t, "m.gguf")
	r.wait(t, d.ID, models.ModelDownloadDone)
	if took := time.Since(began); took < 400*time.Millisecond {
		t.Errorf("took %v, faster than the limit allows", took)
	}

	r2 := newRig(t, map[string][]byte{"m.gguf": big})
	limit.Store(int64(len(big)) / 8) // eight seconds in all
	r2.LimitTo(limit.Load)
	began = time.Now()
	d = r2.start(t, "m.gguf")
	time.Sleep(20 * time.Millisecond)
	limit.Store(0)
	r2.wait(t, d.ID, models.ModelDownloadDone)
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("took %v: the lifted limit still held", took)
	}
}

func TestDownloads_PauseEndsTheWaitOfALimitedDownload(t *testing.T) {
	r := newRig(t, map[string][]byte{"m.gguf": make([]byte, 1<<20)})
	r.LimitTo(func() int64 { return 1000 }) // minutes
	d := r.start(t, "m.gguf")
	time.Sleep(20 * time.Millisecond)
	began := time.Now()
	if err := r.Pause(d.ID); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("the pause took %v", took)
	}
}
