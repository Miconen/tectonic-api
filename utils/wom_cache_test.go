package utils

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tectonic-api/config"
	"tectonic-api/models"
)

// fakeWom serves one competition ending at endsAt, counting requests. fail
// makes it answer 500.
func fakeWom(t *testing.T, endsAt time.Time, hits *atomic.Int32, fail *atomic.Bool, agent *atomic.Value) *WomClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		agent.Store(r.Header.Get("User-Agent"))
		time.Sleep(20 * time.Millisecond) // long enough for concurrent callers to overlap
		if fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(models.WomCompetition{ID: 7, Title: "SOTW", EndsAt: endsAt})
	}))
	t.Cleanup(srv.Close)
	cfg := &config.Config{}
	cfg.WOM.BaseURL = srv.URL
	cfg.WOM.Timeout = 5 * time.Second
	cfg.WOM.UserAgent = "test-agent"
	return NewWomClient(cfg)
}

func TestWomCompetitionCache(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	var hits atomic.Int32
	var fail atomic.Bool
	var agent atomic.Value

	// Finished long ago: kept 10 minutes.
	c := fakeWom(t, now.Add(-2*time.Hour), &hits, &fail, &agent)
	c.now = func() time.Time { return now }
	for range 3 {
		if _, err := c.GetCompetition(7); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("finished competition: %d WOM calls, want 1", hits.Load())
	}
	if agent.Load() != "test-agent" {
		t.Errorf("User-Agent: %v", agent.Load())
	}
	c.now = func() time.Time { return now.Add(9 * time.Minute) }
	_, _ = c.GetCompetition(7)
	c.now = func() time.Time { return now.Add(11 * time.Minute) }
	_, _ = c.GetCompetition(7)
	if hits.Load() != 2 {
		t.Fatalf("after 10 minutes: %d WOM calls, want 2", hits.Load())
	}

	// Callers at the same time share one request.
	hits.Store(0)
	c.now = func() time.Time { return now.Add(time.Hour) }
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { _, _ = c.GetCompetition(7) })
	}
	wg.Wait()
	if hits.Load() != 1 {
		t.Fatalf("concurrent: %d WOM calls, want 1", hits.Load())
	}
}

func TestWomCacheRunningAndFailures(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	var hits atomic.Int32
	var fail atomic.Bool
	var agent atomic.Value

	// Ends in 20 s: never kept past the end.
	c := fakeWom(t, now.Add(20*time.Second), &hits, &fail, &agent)
	c.now = func() time.Time { return now }
	_, _ = c.GetCompetition(7)
	c.now = func() time.Time { return now.Add(10 * time.Second) }
	_, _ = c.GetCompetition(7)
	c.now = func() time.Time { return now.Add(25 * time.Second) }
	_, _ = c.GetCompetition(7)
	if hits.Load() != 2 {
		t.Fatalf("running competition: %d WOM calls, want 2", hits.Load())
	}

	// Failures aren't cached.
	hits.Store(0)
	fail.Store(true)
	c.now = func() time.Time { return now.Add(time.Hour) }
	if _, err := c.GetCompetition(7); err == nil {
		t.Fatal("want an error")
	}
	fail.Store(false)
	if _, err := c.GetCompetition(7); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("after a failure: %d WOM calls, want 2", hits.Load())
	}
}
