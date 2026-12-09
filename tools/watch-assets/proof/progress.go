package proof

import (
	"errors"
	"time"
)

const freshMs = 8000 // stream.Hub.Status requires a completed fragment <8s old.

type chunkTime struct {
	uptime, completed int64 // milliseconds since this remux generation started
}

type hlsProgress struct {
	started     time.Time
	first, last chunkTime
	advanced    bool
}

func (p *hlsProgress) observe(c chunkTime, now time.Time) error {
	if p.started.IsZero() {
		p.started, p.first, p.last = now, c, c
		return nil
	}
	if c.uptime < p.last.uptime {
		return errors.New("HLS uptime regressed")
	}
	// A replay of a once-fresh sample does not remain fresh on our clock.
	if c.completed-p.first.uptime <= now.Sub(p.started).Milliseconds()-freshMs {
		return errors.New("completed HLS fragment fell behind elapsed time")
	}
	// The hub samples uptime and file age separately; sub-second sampling
	// jitter isn't a new segment (the remux targets two-second segments).
	p.advanced = c.completed-p.first.completed >= 1000
	p.last = c
	return nil
}
