package modelhub

import (
	"sync"
	"time"
)

const (
	meterWindow = 10 * time.Second
	meterStep   = 500 * time.Millisecond
)

// meter counts the bytes a download holds and how fast they came over the last seconds.
type meter struct {
	mu      sync.Mutex
	held    int64
	samples []meterSample
}

type meterSample struct {
	at   time.Time
	held int64
}

// set puts the count where a download starts or goes on from, and forgets the speed.
func (m *meter) set(held int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.held, m.samples = held, nil
}

func (m *meter) add(n int64, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.samples) == 0 {
		m.samples = append(m.samples, meterSample{at: now, held: m.held})
	}
	m.held += n
	if now.Sub(m.samples[len(m.samples)-1].at) < meterStep {
		return
	}
	m.samples = append(m.samples, meterSample{at: now, held: m.held})
	for len(m.samples) > 2 && now.Sub(m.samples[0].at) > meterWindow {
		m.samples = m.samples[1:]
	}
}

// read is the count and the speed in bytes per second; the speed is zero until it is known, and once nothing arrives any more.
func (m *meter) read(now time.Time) (held, perSecond int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.samples) < 2 {
		return m.held, 0
	}
	first, last := m.samples[0], m.samples[len(m.samples)-1]
	if now.Sub(last.at) > meterWindow {
		return m.held, 0
	}
	return m.held, int64(float64(last.held-first.held) / now.Sub(first.at).Seconds())
}
