package modelhub

import "time"

// pace holds a download to a number of bytes a second. The sender feels the wait: it can send no faster than the bytes are taken.
type pace struct {
	rate int64
	from time.Time
	sent int64
}

// after counts n bytes that have just come and says how long to wait before taking more. A rate of 0 is no limit.
func (p *pace) after(n, rate int64, now time.Time) time.Duration {
	if rate != p.rate {
		*p = pace{rate: rate, from: now}
	}
	if rate <= 0 {
		return 0
	}
	p.sent += n
	due := p.from.Add(time.Duration(float64(p.sent) / float64(rate) * float64(time.Second)))
	if wait := due.Sub(now); wait > 0 {
		return wait
	}
	// Slower than the limit: what was not used is not saved up, or a burst would follow.
	p.from, p.sent = now, 0
	return 0
}
