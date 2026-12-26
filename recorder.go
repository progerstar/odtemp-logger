package main

import (
	"context"
	"sync"
	"time"
)

type sampleSlot struct {
	end    time.Time
	sample SensorSample
}

// Keep the latest value of each of the two most recent intervals. While one
// destination is slow, a burst within one interval must not evict the other.
// The mutex is never held during I/O.
type sampleRecorder struct {
	period  time.Duration
	wake    chan struct{}
	mu      sync.Mutex
	pending []sampleSlot
}

func (r *sampleRecorder) offer(s SensorSample) {
	end := s.At.Truncate(r.period).Add(r.period)
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := len(r.pending); n > 0 {
		last := &r.pending[n-1]
		switch {
		case s.Gen < last.sample.Gen:
			return
		case s.Gen != last.sample.Gen:
			r.pending = r.pending[:0]
		case s.At.Before(last.sample.At):
			return
		case end.Equal(last.end):
			last.sample = s
			return
		}
	}
	if len(r.pending) == cap(r.pending) {
		r.pop()
	}
	r.pending = append(r.pending, sampleSlot{end: end, sample: s})
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Caller holds r.mu.
func (r *sampleRecorder) pop() {
	copy(r.pending, r.pending[1:])
	r.pending = r.pending[:len(r.pending)-1]
}

// Return the next interval and remove it only once its deadline has passed.
func (r *sampleRecorder) next() (sampleSlot, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.pending) == 0 {
		return sampleSlot{}, false
	}
	slot := r.pending[0]
	if time.Now().Before(slot.end) {
		return slot, false
	}
	r.pop()
	return slot, true
}

func startPeriodicSampleRecorder(wg *sync.WaitGroup, quit <-chan struct{}, ds *DeviceState, period time.Duration, record func(SensorSample)) *sampleRecorder {
	r := &sampleRecorder{period: period, wake: make(chan struct{}, 1), pending: make([]sampleSlot, 0, 2)}
	wg.Go(func() {
		timer := time.NewTimer(period)
		defer timer.Stop()
		var lastEnd time.Time
		var lastGen uint64
		for {
			slot, due := r.next()
			if due {
				select {
				case <-quit:
					return
				default:
				}
				// A late arrival is eligible until its interval has been recorded.
				s := slot.sample
				duplicate := s.Gen == lastGen && slot.end.Equal(lastEnd)
				if duplicate || !ds.isCurrent(s.Gen) {
					continue
				}
				lastEnd, lastGen = slot.end, s.Gen
				record(s)
				continue
			}

			var tick <-chan time.Time
			if !slot.end.IsZero() {
				timer.Reset(time.Until(slot.end))
				tick = timer.C
			}
			select {
			case <-quit:
				return
			case <-r.wake:
			case <-tick:
			}
		}
	})
	return r
}

const shutdownGrace = 3 * time.Second

// Let an in-flight POST finish, then cancel its request if it is still pending.
// The log and HID handle remain open until all workers have returned.
func waitForWorkers(wg *sync.WaitGroup, cancelUploads context.CancelFunc) {
	timer := time.AfterFunc(shutdownGrace, cancelUploads)
	defer timer.Stop()
	defer cancelUploads()
	wg.Wait()
}
