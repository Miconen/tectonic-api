package routes

import (
	"net/http"

	"tectonic-api/handlers"

	"github.com/danielgtaylor/huma/v2"
)

func RegisterRequestRoutes(api huma.API, s *handlers.Server) {
	register(api, s, huma.Operation{
		OperationID: "create-request",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/requests",
		Summary:     "Submit a member request for approval",
		Description: "A PB, split, CA or achievement request, saved as pending. Every member on it must be a member of the guild. " +
			"The points it gives are worked out now from the guild's point sources and stay fixed: approving gives exactly that. " +
			"Send the Discord message refs here, or with set-request-message once the message is posted. " +
			"A member who leaves has their pending requests cancelled: every one they submitted, and every PB or CA they are on.",
		Tags: []string{"Requests"},
	}, s.CreateRequest)

	register(api, s, huma.Operation{
		OperationID: "list-requests",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/requests",
		Summary:     "List member requests",
		Description: "Pending requests by default, oldest first. Each lists its members with their points now.",
		Tags:        []string{"Requests"},
	}, s.ListRequests)

	register(api, s, huma.Operation{
		OperationID: "get-request",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/requests/{request_id}",
		Summary:     "Get a member request",
		Tags:        []string{"Requests"},
	}, s.GetRequest)

	register(api, s, huma.Operation{
		OperationID: "set-request-message",
		Method:      http.MethodPatch,
		Path:        "/api/v1/guilds/{guild_id}/requests/{request_id}/message",
		Summary:     "Record where a request was posted on Discord",
		Description: "Only the refs sent change. The member's message holds the screenshot and must never be deleted.",
		Tags:        []string{"Requests"},
	}, s.SetRequestMessage)

	register(api, s, huma.Operation{
		OperationID: "approve-request",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/requests/{request_id}/approve",
		Summary:     "Approve a pending request",
		Description: "Does the request's write in the same action: a PB creates its record and, if it takes #1, gives the team the " +
			"request's points; a split gives the submitter its points; a CA is completed for every member and gives each of them its " +
			"points, also those who had already completed it; an achievement is given to the submitter. A request already resolved is 409.",
		Tags: []string{"Requests"},
	}, s.ApproveRequest)

	register(api, s, huma.Operation{
		OperationID: "deny-request",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/requests/{request_id}/deny",
		Summary:     "Deny a pending request",
		Description: "The reason, if any, is kept on the request and on its history action. A request already resolved is 409.",
		Tags:        []string{"Requests"},
	}, s.DenyRequest)
}
