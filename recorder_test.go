package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestRecorderAcceptsDelayedSampleOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var wg sync.WaitGroup
		quit := make(chan struct{})
		ds := &DeviceState{}
		ds.setDevice(nil)
		var got []float64
		recorder := startPeriodicSampleRecorder(&wg, quit, ds, time.Millisecond, func(s SensorSample) {
			got = append(got, s.Temperature)
		})
		synctest.Wait()
		for i := range 5 {
			start := time.Now()
			time.Sleep(990 * time.Microsecond)
			sample := ds.addSample(time.Now(), float64(i), 0, false)
			if i == 2 {
				// Preemption between reading the clock and offering the sample.
				time.Sleep(20 * time.Microsecond)
			}
			recorder.offer(sample)
			synctest.Wait()
			time.Sleep(time.Until(start.Add(1500 * time.Microsecond)))
			synctest.Wait()
			// A second delivery of the same slot must not produce another entry.
			recorder.offer(sample)
			synctest.Wait()
			time.Sleep(500 * time.Microsecond)
		}
		close(quit)
		wg.Wait()
		if !slices.Equal(got, []float64{0, 1, 2, 3, 4}) {
			t.Fatalf("recorded temperatures: %v", got)
		}
	})
}

func TestRecorderKeepsLastSampleAndRejectsOldConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ds := &DeviceState{}
		ds.setDevice(nil)
		quit := make(chan struct{})
		var wg sync.WaitGroup
		var got []float64
		recorder := startPeriodicSampleRecorder(&wg, quit, ds, time.Second, func(s SensorSample) { got = append(got, s.Temperature) })
		recorder.offer(ds.addSample(time.Now(), 1, 0, false))
		time.Sleep(500 * time.Millisecond)
		recorder.offer(ds.addSample(time.Now(), 2, 0, false))
		time.Sleep(500 * time.Millisecond)
		synctest.Wait()

		old := ds.addSample(time.Now(), 3, 0, false)
		recorder.offer(old)
		synctest.Wait()
		ds.clearDevice(disconnected)
		ds.setDevice(nil)
		time.Sleep(time.Second)
		recorder.offer(old)
		synctest.Wait()
		recorder.offer(ds.addSample(time.Now(), 4, 0, false))
		time.Sleep(time.Second)
		synctest.Wait()
		close(quit)
		wg.Wait()
		if !slices.Equal(got, []float64{2, 4}) {
			t.Fatalf("recorded temperatures: %v", got)
		}
	})
}

type uploadTransport func(*http.Request) (*http.Response, error)

func (f uploadTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestShutdownWaitsForUpload(t *testing.T) {
	for _, test := range []struct {
		name     string
		delay    time.Duration
		wantWait time.Duration
		wantErr  error
	}{
		{"completes", time.Second, time.Second, nil},
		{"stalled", time.Minute, shutdownGrace, context.Canceled},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ds := &DeviceState{}
				ds.setDevice(nil)
				quit := make(chan struct{})
				started := make(chan struct{})
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				c, err := NewCloudClient(CloudConfig{BaseURL: defaultCloudBaseURL, DeviceID: "room", WriteToken: validCloudToken()})
				if err != nil {
					t.Fatal(err)
				}
				c.client.Transport = uploadTransport(func(r *http.Request) (*http.Response, error) {
					close(started)
					select {
					case <-time.After(test.delay):
						return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader(""))}, nil
					case <-r.Context().Done():
						return nil, r.Context().Err()
					}
				})
				var wg sync.WaitGroup
				var uploadErr error
				recorder := startPeriodicSampleRecorder(&wg, quit, ds, time.Second, func(s SensorSample) {
					uploadErr = c.PostSampleWithTimeout(ctx, s)
				})
				recorder.offer(ds.addSample(time.Now(), 20, 0, false))
				<-started
				// A blocked upload must not block the reader, or start a new POST on exit.
				for i := range 20 {
					recorder.offer(ds.addSample(time.Now(), float64(i), 0, false))
				}
				stop := time.Now()
				close(quit)
				waitForWorkers(&wg, cancel)
				if elapsed := time.Since(stop); elapsed != test.wantWait || !errors.Is(uploadErr, test.wantErr) {
					t.Fatalf("shutdown took %v, upload returned %v", elapsed, uploadErr)
				}
			})
		})
	}
}

func TestRecorderKeepsAdjacentIntervalsDuringSlowWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var wg sync.WaitGroup
		quit := make(chan struct{})
		ds := &DeviceState{}
		ds.setDevice(nil)
		var got []float64
		recorder := startPeriodicSampleRecorder(&wg, quit, ds, time.Second, func(s SensorSample) {
			got = append(got, s.Temperature)
			if len(got) == 1 {
				time.Sleep(1100 * time.Millisecond)
			}
		})
		start := time.Now()
		for i, ms := range []time.Duration{0, 1990, 2010, 2020} {
			time.Sleep(time.Until(start.Add(ms * time.Millisecond)))
			recorder.offer(ds.addSample(time.Now(), float64(i+1), 0, false))
		}
		time.Sleep(time.Second)
		close(quit)
		wg.Wait()
		if !slices.Equal(got, []float64{1, 2, 4}) {
			t.Fatalf("recorded temperatures: %v", got)
		}
	})
}
