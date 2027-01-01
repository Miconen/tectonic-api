package routes

import (
	"net/http"

	"tectonic-api/changefeed"
	"tectonic-api/handlers"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"
)

// The change feed is a long-lived GET, so it registers through sse.Register
// rather than register (it's read-only: no action to record).
func RegisterChangeFeedRoutes(api huma.API, s *handlers.Server) {
	sse.Register(api, huma.Operation{
		OperationID: "stream-changes",
		Method:      http.MethodGet,
		Path:        "/api/v1/changes",
		Summary:     "Stream change notifications",
		Description: "Server-sent events: a notification after every committed write, with the history action ID as the event ID. " +
			"There is no backlog, so resync on every (re)connect. A client that falls behind is disconnected. " +
			"A `: ping` comment is sent every 25 seconds.",
		Tags: []string{"Changes"},
	}, changefeed.Types, s.StreamChanges)
}
