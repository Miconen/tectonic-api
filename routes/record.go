package routes

import (
	"net/http"

	"tectonic-api/handlers"

	"github.com/danielgtaylor/huma/v2"
)

func RegisterRecordRoutes(api huma.API, s *handlers.Server) {
	register(api, s, huma.Operation{
		OperationID: "get-guild-records",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/records",
		Summary:     "Get all guild records",
		Tags:        []string{"Record"},
	}, s.GetGuildRecords)

	register(api, s, huma.Operation{
		OperationID: "create-record",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/records",
		Summary:     "Add a new record to guild",
		Tags:        []string{"Record"},
	}, s.CreateRecord)

	register(api, s, huma.Operation{
		OperationID: "preview-record",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/records/{boss}/preview",
		Summary:     "Preview where a record would rank",
		Description: "Ranks the value against the boss's records as create-record would, without saving anything. " +
			"Solo bosses count each member's best record only; ties go to the older record.",
		Tags: []string{"Record"},
	}, s.PreviewRecord)

	register(api, s, huma.Operation{
		OperationID: "get-boss-ranking",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/records/{boss}/ranking",
		Summary:     "A boss's whole ranking",
		Description: "Every ranked record for the boss, best first, as preview-record ranks them. " +
			"Solo bosses count each member's best record only.",
		Tags: []string{"Record"},
	}, s.GetBossRanking)

	register(api, s, huma.Operation{
		OperationID: "update-record",
		Method:      http.MethodPatch,
		Path:        "/api/v1/guilds/{guild_id}/records/id/{record_id}",
		Summary:     "Edit a record",
		Description: "Replaces the record's boss, value, members and date, with the same checks as create-record. " +
			"Points the record gave stay as they are.",
		Tags: []string{"Record"},
	}, s.UpdateRecord)

	register(api, s, huma.Operation{
		OperationID: "remove-record",
		Method:      http.MethodDelete,
		Path:        "/api/v1/guilds/{guild_id}/records/id/{record_id}",
		Summary:     "Remove a record from guild",
		Tags:        []string{"Record"},
	}, s.RemoveRecord)

	register(api, s, huma.Operation{
		OperationID: "clear-boss-records",
		Method:      http.MethodDelete,
		Path:        "/api/v1/guilds/{guild_id}/records/{boss}/clear",
		Summary:     "Clear all records for a boss",
		Tags:        []string{"Record"},
	}, s.ClearBossRecords)

	register(api, s, huma.Operation{
		OperationID: "revert-top-record",
		Method:      http.MethodDelete,
		Path:        "/api/v1/guilds/{guild_id}/records/{boss}/revert",
		Summary:     "Revert top record (delete #1, next best becomes #1)",
		Tags:        []string{"Record"},
	}, s.RevertTopRecord)
}
