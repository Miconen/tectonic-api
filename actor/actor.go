// Package actor reads who is behind a request, for the history of changes
// (ADR 0001). Clients send it in headers; the API trusts them, like it trusts
// X-Actor-ID in the logs, until per-app keys exist (#96).
package actor

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// IDHeader is the Discord user ID behind the request, or "system" for an
	// automated job.
	IDHeader = "X-Actor-ID"
	// NameHeader is their display name at the time, percent-encoded UTF-8.
	NameHeader = "X-Actor-Name"
	// ClientHeader names the app making the request: bot, website, sync, bingo.
	ClientHeader = "X-Client"
	// ReasonHeader is an optional reason for the change, percent-encoded UTF-8.
	ReasonHeader = "X-Reason"

	// Unknown stands in for a missing actor or client.
	Unknown = "unknown"

	maxName   = 100
	maxReason = 500
)

var (
	validID     = regexp.MustCompile(`^([0-9]{1,32}|system)$`)
	validClient = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
)

// Actor is who made a change, from which app, and why.
type Actor struct {
	ID     string
	Name   string
	Client string
	Reason string
}

// Known reports whether the request said who and which app it came from.
func (a Actor) Known() bool {
	return a.ID != Unknown && a.Client != Unknown
}

type ctxKey struct{}

// Middleware reads the actor headers into the request context. Missing or
// invalid values become Unknown rather than failing the request, so clients
// that don't send them yet keep working.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), ctxKey{}, Parse(r.Header))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Parse reads an Actor from request headers.
func Parse(h http.Header) Actor {
	a := Actor{ID: Unknown, Client: Unknown}
	if id := h.Get(IDHeader); validID.MatchString(id) {
		a.ID = id
	}
	if c := strings.ToLower(h.Get(ClientHeader)); validClient.MatchString(c) {
		a.Client = c
	}
	a.Name = decode(h.Get(NameHeader), maxName)
	a.Reason = decode(h.Get(ReasonHeader), maxReason)
	return a
}

// From returns the request's actor, or an unknown one outside a request.
func From(ctx context.Context) Actor {
	if a, ok := ctx.Value(ctxKey{}).(Actor); ok {
		return a
	}
	return Actor{ID: Unknown, Client: Unknown}
}

// WithActor returns ctx carrying a, for automated jobs and tests.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, ctxKey{}, a)
}

func decode(v string, max int) string {
	if v == "" {
		return ""
	}
	s, err := url.PathUnescape(v)
	if err != nil || !utf8.ValidString(s) {
		s = v
	}
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max])
	}
	return s
}
