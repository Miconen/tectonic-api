package utils

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"tectonic-api/config"
	"tectonic-api/logging"
	"tectonic-api/models"
)

type Wom struct {
	Id          int    `json:"id"`
	DisplayName string `json:"displayName"`
}

type WomClient struct {
	baseURL    string
	userAgent  string
	httpClient *http.Client

	// Competitions are cached so previews, rule edits and switching back and
	// forth don't each call WOM, and calls for the same URL at once share one
	// request.
	mu     sync.Mutex
	cache  map[string]cached
	flight singleflight.Group
	now    func() time.Time
}

type cached struct {
	value   any
	expires time.Time
}

// How long WOM answers are kept. A competition that ended over an hour ago
// won't change, so it's kept longer; a running one never past its end, so a
// payout right after it ends sees the final standings.
const (
	womShortTTL    = time.Minute
	womFinishedTTL = 10 * time.Minute
	womSettle      = time.Hour
)

type WomAPIError struct {
	StatusCode int
	Message    string
}

func (e *WomAPIError) Error() string {
	return fmt.Sprintf("wom api error: %d - %s", e.StatusCode, e.Message)
}

func NewWomClient(cfg *config.Config) *WomClient {
	return &WomClient{
		baseURL:   cfg.WOM.BaseURL,
		userAgent: cfg.WOM.UserAgent,
		httpClient: &http.Client{
			Timeout: cfg.WOM.Timeout,
		},
		cache: map[string]cached{},
		now:   time.Now,
	}
}

func (c *WomClient) GetWom(rsn models.RSN) (Wom, error) {
	url := c.baseURL + "/players/" + string(rsn)
	return handleResponse[Wom](url, c)
}

// GetCompetition is cached; callers must not change what it returns.
func (c *WomClient) GetCompetition(id int) (models.WomCompetition, error) {
	url := c.baseURL + "/competitions/" + strconv.Itoa(id)
	return getCached(c, url, func(comp models.WomCompetition) time.Time {
		now := c.now()
		switch {
		case now.Sub(comp.EndsAt) > womSettle:
			return now.Add(womFinishedTTL)
		case comp.EndsAt.After(now) && comp.EndsAt.Before(now.Add(womShortTTL)):
			return comp.EndsAt
		default:
			return now.Add(womShortTTL)
		}
	})
}

// GetGroupCompetitions returns every competition of a group. WOM doesn't page
// this endpoint (it ignores limit and offset) or sort it by date.
func (c *WomClient) GetGroupCompetitions(groupID int) ([]models.WomCompetition, error) {
	url := c.baseURL + "/groups/" + strconv.Itoa(groupID) + "/competitions"
	return getCached(c, url, func([]models.WomCompetition) time.Time { return c.now().Add(womShortTTL) })
}

// getCached answers from the cache while fresh, else fetches once for every
// caller waiting on the same URL. Failures aren't cached.
func getCached[T any](c *WomClient, url string, expiry func(T) time.Time) (T, error) {
	c.mu.Lock()
	if hit, ok := c.cache[url]; ok && c.now().Before(hit.expires) {
		c.mu.Unlock()
		return hit.value.(T), nil
	}
	c.mu.Unlock()

	v, err, _ := c.flight.Do(url, func() (any, error) {
		v, err := handleResponse[T](url, c)
		if err != nil {
			return v, err
		}
		c.mu.Lock()
		for k, e := range c.cache {
			if !c.now().Before(e.expires) {
				delete(c.cache, k)
			}
		}
		c.cache[url] = cached{value: v, expires: expiry(v)}
		c.mu.Unlock()
		return v, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return v.(T), nil
}

func handleResponse[T any](url string, c *WomClient) (T, error) {
	var result T

	ctx, cancel := context.WithTimeout(context.Background(), c.httpClient.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		logging.Get().Error("failed to create wom api request", "url", url, "error", err)
		return result, err
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}

	// Send request and handle timeout errors
	response, err := c.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			logging.Get().Error("wom request timed out", "url", url, "timeout", c.httpClient.Timeout, "error", err)
			return result, &WomAPIError{StatusCode: http.StatusGatewayTimeout, Message: "request timed out"}
		}
		logging.Get().Error("wom request failed", "url", url, "error", err)
		return result, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		msg := fmt.Sprintf("unexpected status code %d", response.StatusCode)
		if response.StatusCode == http.StatusNotFound {
			msg = "resource not found"
		}
		logging.Get().Error("wom api error", "status", response.StatusCode, "message", msg)
		return result, &WomAPIError{StatusCode: response.StatusCode, Message: msg}
	}

	err = json.NewDecoder(response.Body).Decode(&result)
	if err != nil {
		logging.Get().Error("failed to decode wom response", "error", err)
		return result, err
	}

	return result, nil
}

// RestoreSeparators works around WOM turning "_" and "-" in display names into
// spaces. Where the display name has a space and the input RSN has "_" or "-"
// at the same position, the input's character is kept. Casing comes from WOM.
func RestoreSeparators(displayName string, input models.RSN) string {
	display := []rune(displayName)
	in := []rune(string(input))
	if len(display) != len(in) {
		return displayName
	}
	for i, r := range display {
		if r == ' ' && (in[i] == '_' || in[i] == '-') {
			display[i] = in[i]
		}
	}
	return string(display)
}
