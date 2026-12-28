// Package post sends satellite observations to an HTTP endpoint, such as
// Vector's http_server source.
package post

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

const (
	queueSize = 300_000 // observations; about 200 bytes each
	batchSize = 5_000
	interval  = 10 * time.Second
	maxDelay  = time.Minute
)

// Observation is one satellite's signal, as seen at one moment.  The JSON
// names match the database columns.
type Observation struct {
	Timestamp     time.Time `json:"timestamp"`
	Constellation string    `json:"constellation"`
	Name          string    `json:"name"`
	Band          string    `json:"band"`
	Frequency     string    `json:"frequency"`
	SatelliteID   int       `json:"satelliteid"`
	Antenna       string    `json:"antenna"`
	Receiver      string    `json:"receiver"`
	Azimuth       int       `json:"azimuth"`
	Elevation     int       `json:"elev"`
	SNR           int       `json:"snr"`
}

// Poster queues observations and sends them in batches, as newline-delimited
// JSON.
type Poster struct {
	url      string
	client   *http.Client
	queue    chan Observation
	interval time.Duration // between batches
	delay    time.Duration // before the first retry
	dropped  int           // since the last warning; used only by Add
	warned   time.Time
}

// New returns a Poster for url. It sends nothing until Run is called.
func New(url string) *Poster {
	return &Poster{
		url:      url,
		client:   &http.Client{Timeout: 30 * time.Second},
		queue:    make(chan Observation, queueSize),
		interval: interval,
		delay:    time.Second,
	}
}

// Add queues an observation.  It never blocks: if the queue is full, because
// the server has been away too long, the observation is dropped.  It must not
// be called concurrently.
func (p *Poster) Add(o Observation) {
	select {
	case p.queue <- o:
	default:
		p.dropped++
		if time.Since(p.warned) > time.Minute {
			slog.Error("Queue is full, dropping observations", "dropped", p.dropped)
			p.warned = time.Now()
			p.dropped = 0
		}
	}
}

// Run sends queued observations until ctx is done.
func (p *Poster) Run(ctx context.Context) {
	t := time.NewTicker(p.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for {
			batch := p.next()
			if len(batch) == 0 {
				break
			}
			if !p.send(ctx, batch) {
				return
			}
		}
	}
}

// next returns what's queued now, up to batchSize.
func (p *Poster) next() []Observation {
	var batch []Observation
	for len(batch) < batchSize {
		select {
		case o := <-p.queue:
			batch = append(batch, o)
		default:
			return batch
		}
	}
	return batch
}

// send sends a batch, retrying until it's accepted or refused for good.  It
// returns false if ctx ended first.
func (p *Poster) send(ctx context.Context, batch []Observation) bool {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	for _, o := range batch {
		if err := enc.Encode(o); err != nil {
			slog.Error("Unable to encode observation", "error", err)
		}
	}
	delay := p.delay
	for {
		retry, err := p.post(ctx, b.Bytes())
		if err == nil {
			return true
		}
		if ctx.Err() != nil {
			return false
		}
		if !retry {
			slog.Error("Server refused observations, dropping them", "count", len(batch), "error", err)
			return true
		}
		slog.Error("Unable to send observations, will retry", "error", err, "delay", delay)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(delay):
		}
		delay = min(delay*2, maxDelay)
	}
}

// post makes one attempt, and reports whether a failure is worth retrying.
func (p *Poster) post(ctx context.Context, body []byte) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-ndjson")
	resp, err := p.client.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body) // Lets the connection be reused.
	if resp.StatusCode/100 == 2 {
		return false, nil
	}
	retry = resp.StatusCode/100 == 5 || resp.StatusCode == http.StatusTooManyRequests
	return retry, fmt.Errorf("server returned %s", resp.Status)
}
