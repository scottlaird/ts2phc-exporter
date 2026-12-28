package post

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

var when = time.Date(2026, 12, 28, 1, 2, 3, 456789012, time.UTC)

// start runs a Poster against a server that gives each status in turn, then
// 200. The channel gets the satellite IDs of each request.
func start(t *testing.T, statuses ...int) (*Poster, chan []int) {
	t.Helper()
	got := make(chan []int, 100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ids []int
		for s := bufio.NewScanner(r.Body); s.Scan(); {
			var o Observation
			if err := json.Unmarshal(s.Bytes(), &o); err != nil {
				t.Errorf("bad line %q: %v", s.Text(), err)
			}
			if !o.Timestamp.Equal(when) {
				t.Errorf("timestamp = %v, want %v", o.Timestamp, when)
			}
			ids = append(ids, o.SatelliteID)
		}
		if len(statuses) > 0 {
			w.WriteHeader(statuses[0])
			statuses = statuses[1:]
		}
		got <- ids
	}))
	p := New(srv.URL)
	p.interval, p.delay = 5*time.Millisecond, time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; srv.Close() })
	return p, got
}

func want(t *testing.T, got chan []int, id int) {
	t.Helper()
	select {
	case ids := <-got:
		if len(ids) != 1 || ids[0] != id {
			t.Errorf("got satellites %v, want [%d]", ids, id)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("no request for satellite %d", id)
	}
}

func TestRetry(t *testing.T) {
	p, got := start(t, 503, 429)
	p.Add(Observation{Timestamp: when, SatelliteID: 1})
	for i := 0; i < 3; i++ {
		want(t, got, 1)
	}
	p.Add(Observation{Timestamp: when, SatelliteID: 2})
	want(t, got, 2)
}

func TestRefused(t *testing.T) {
	p, got := start(t, 400)
	p.Add(Observation{Timestamp: when, SatelliteID: 1})
	want(t, got, 1)
	p.Add(Observation{Timestamp: when, SatelliteID: 2})
	want(t, got, 2)
}

func TestBatches(t *testing.T) {
	p := New("http://unused.invalid")
	for i := 0; i < batchSize+1; i++ {
		p.Add(Observation{})
	}
	if got := len(p.next()); got != batchSize {
		t.Errorf("first batch has %d, want %d", got, batchSize)
	}
	if got := len(p.next()); got != 1 {
		t.Errorf("second batch has %d, want 1", got)
	}
}

func TestFullQueueDoesNotBlock(t *testing.T) {
	p := New("http://unused.invalid")
	p.queue = make(chan Observation, 1)
	for i := 0; i < 3; i++ {
		p.Add(Observation{})
	}
	if got := len(p.next()); got != 1 {
		t.Errorf("queue held %d, want 1", got)
	}
}
