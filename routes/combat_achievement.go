package routes

import (
	"net/http"

	"tectonic-api/handlers"

	"github.com/danielgtaylor/huma/v2"
)

func RegisterCombatAchievementRoutes(api huma.API, s *handlers.Server) {
	register(api, s, huma.Operation{
		OperationID: "get-guild-combat-achievements",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/combat-achievements",
		Summary:     "Get guild combat achievements",
		Tags:        []string{"CombatAchievement"},
	}, s.GetGuildCombatAchievements)

	register(api, s, huma.Operation{
		OperationID: "create-combat-achievement",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/combat-achievements",
		Summary:     "Create a combat achievement for a guild",
		Tags:        []string{"CombatAchievement"},
	}, s.CreateCombatAchievement)

	register(api, s, huma.Operation{
		OperationID: "delete-combat-achievement",
		Method:      http.MethodDelete,
		Path:        "/api/v1/guilds/{guild_id}/combat-achievements/{ca_name}",
		Summary:     "Delete a combat achievement from a guild",
		Tags:        []string{"CombatAchievement"},
	}, s.DeleteCombatAchievement)

	register(api, s, huma.Operation{
		OperationID: "complete-combat-achievement",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/combat-achievements/{ca_name}/complete",
		Summary:     "Complete a combat achievement",
		Tags:        []string{"CombatAchievement"},
	}, s.CompleteCombatAchievement)

	register(api, s, huma.Operation{
		OperationID: "give-user-combat-achievement",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/users/{user_id}/combat-achievements/{ca_name}",
		Summary:     "Grant a combat achievement to a user",
		Tags:        []string{"CombatAchievement"},
	}, s.GiveUserCombatAchievement)

	register(api, s, huma.Operation{
		OperationID: "remove-user-combat-achievement",
		Method:      http.MethodDelete,
		Path:        "/api/v1/guilds/{guild_id}/users/{user_id}/combat-achievements/{ca_name}",
		Summary:     "Remove a combat achievement from a user",
		Tags:        []string{"CombatAchievement"},
	}, s.RemoveUserCombatAchievement)
}
