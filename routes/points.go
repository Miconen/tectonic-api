package routes

import (
	"net/http"

	"tectonic-api/handlers"

	"github.com/danielgtaylor/huma/v2"
)

func RegisterPointRoutes(api huma.API, s *handlers.Server) {
	register(api, s, huma.Operation{
		OperationID: "update-points",
		Method:      http.MethodPut,
		Path:        "/api/v1/guilds/{guild_id}/users/{user_ids}/points/{point_event}",
		Summary:     "Update user(s) points by event",
		Tags:        []string{"Points"},
	}, s.UpdatePoints)

	register(api, s, huma.Operation{
		OperationID: "update-points-custom",
		Method:      http.MethodPut,
		Path:        "/api/v1/guilds/{guild_id}/users/{user_ids}/points/custom/{points}",
		Summary:     "Update user(s) points with custom amount",
		Tags:        []string{"Points"},
	}, s.UpdatePointsCustom)

	register(api, s, huma.Operation{
		OperationID: "give-custom-award",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/points/custom",
		Summary:     "Give members a custom amount of points, with a reason",
		Description: "One action holding the reason, one point award per member. Listed users who aren't members are skipped; none matching is 404.",
		Tags:        []string{"Points"},
	}, s.GiveCustomAward)

	register(api, s, huma.Operation{
		OperationID: "get-point-sources",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/points",
		Summary:     "Get guild point sources",
		Tags:        []string{"Points"},
	}, s.GetPointSources)

	register(api, s, huma.Operation{
		OperationID: "update-guild-point-source",
		Method:      http.MethodPut,
		Path:        "/api/v1/guilds/{guild_id}/points/{point_source}/{points}",
		Summary:     "Update a guild point source",
		Tags:        []string{"Points"},
	}, s.UpdateGuildPointSource)
}
