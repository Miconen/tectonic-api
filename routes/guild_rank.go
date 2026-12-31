package routes

import (
	"net/http"

	"tectonic-api/handlers"

	"github.com/danielgtaylor/huma/v2"
)

func RegisterGuildRankRoutes(api huma.API, s *handlers.Server) {
	register(api, s, huma.Operation{
		OperationID: "get-guild-ranks",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/ranks",
		Summary:     "Get guild rank tiers",
		Tags:        []string{"Guild Rank"},
	}, s.GetGuildRanks)

	register(api, s, huma.Operation{
		OperationID: "create-guild-rank",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/ranks",
		Summary:     "Create a guild rank tier",
		Tags:        []string{"Guild Rank"},
	}, s.CreateGuildRank)

	register(api, s, huma.Operation{
		OperationID: "update-guild-rank",
		Method:      http.MethodPut,
		Path:        "/api/v1/guilds/{guild_id}/ranks/{name}",
		Summary:     "Update a guild rank tier",
		Tags:        []string{"Guild Rank"},
	}, s.UpdateGuildRank)

	register(api, s, huma.Operation{
		OperationID: "delete-guild-rank",
		Method:      http.MethodDelete,
		Path:        "/api/v1/guilds/{guild_id}/ranks/{name}",
		Summary:     "Delete a guild rank tier",
		Tags:        []string{"Guild Rank"},
	}, s.DeleteGuildRank)
}
