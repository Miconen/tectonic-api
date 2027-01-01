package routes

import (
	"context"
	"net/http"

	"tectonic-api/handlers"

	"github.com/danielgtaylor/huma/v2"
)

// register adds an operation to the API. Every operation that isn't a GET or
// HEAD is a write: it runs through handlers.WithAction, which records an
// action (kind = the operation ID) in the same transaction as the write.
// Always register through this, never huma.Register directly.
func register[I, O any](api huma.API, s *handlers.Server, op huma.Operation, h func(context.Context, *I) (*O, error)) {
	if op.Method != http.MethodGet && op.Method != http.MethodHead {
		h = handlers.WithAction(s, op.OperationID, h)
	}
	huma.Register(api, op, h)
}

// registerRead adds a non-GET operation that doesn't write, such as a preview
// whose input is too big for a query string. It runs without an action, so it
// must never write.
func registerRead[I, O any](api huma.API, op huma.Operation, h func(context.Context, *I) (*O, error)) {
	huma.Register(api, op, h)
}
