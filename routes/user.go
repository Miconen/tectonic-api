package routes

import (
	"net/http"

	"tectonic-api/handlers"

	"github.com/danielgtaylor/huma/v2"
)

func RegisterUserRoutes(api huma.API, s *handlers.Server) {
	register(api, s, huma.Operation{
		OperationID: "create-user",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/users",
		Summary:     "Create / Initialize a new user",
		Tags:        []string{"User"},
	}, s.CreateUser)

	register(api, s, huma.Operation{
		OperationID: "get-basic-users-by-id",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/users/basic/{user_ids}",
		Summary:     "Get one or more basic users by ID(s)",
		Tags:        []string{"User"},
	}, s.GetBasicUsers)

	register(api, s, huma.Operation{
		OperationID: "get-users-by-id",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/users/{user_ids}",
		Summary:     "Get one or more users by ID(s)",
		Tags:        []string{"User"},
	}, s.GetUsersById)

	register(api, s, huma.Operation{
		OperationID: "get-users-by-rsn",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/users/rsn/{rsns}",
		Summary:     "Get one or more users by RSN(s)",
		Tags:        []string{"User"},
	}, s.GetUsersByRsn)

	register(api, s, huma.Operation{
		OperationID: "get-users-by-wom",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/users/wom/{wom_ids}",
		Summary:     "Get one or more users by WOM ID(s)",
		Tags:        []string{"User"},
	}, s.GetUsersByWom)

	register(api, s, huma.Operation{
		OperationID: "get-user-records",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/users/{user_id}/records",
		Summary:     "Get user records",
		Tags:        []string{"User"},
	}, s.GetUserRecords)

	register(api, s, huma.Operation{
		OperationID: "remove-user-records",
		Method:      http.MethodDelete,
		Path:        "/api/v1/guilds/{guild_id}/users/{user_id}/records",
		Summary:     "Remove every record the user is part of",
		Description: "Deletes the whole record, so teammates lose it too. The user is kept. Returns the deleted records.",
		Tags:        []string{"User"},
	}, s.RemoveUserRecords)

	register(api, s, huma.Operation{
		OperationID: "get-user-events",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/users/{user_id}/events",
		Summary:     "Get user events",
		Tags:        []string{"User"},
	}, s.GetUserEvents)

	register(api, s, huma.Operation{
		OperationID: "get-user-achievements",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/users/{user_id}/achievements",
		Summary:     "Get user achievements",
		Tags:        []string{"User"},
	}, s.GetUserAchievements)

	register(api, s, huma.Operation{
		OperationID: "remove-user-by-id",
		Method:      http.MethodDelete,
		Path:        "/api/v1/guilds/{guild_id}/users/{user_id}",
		Summary:     "Delete a user by User ID",
		Tags:        []string{"User"},
	}, s.RemoveUserById)

	register(api, s, huma.Operation{
		OperationID: "remove-user-by-rsn",
		Method:      http.MethodDelete,
		Path:        "/api/v1/guilds/{guild_id}/users/rsn/{rsn}",
		Summary:     "Delete a user by RSN",
		Tags:        []string{"User"},
	}, s.RemoveUserByRsn)

	register(api, s, huma.Operation{
		OperationID: "remove-user-by-wom",
		Method:      http.MethodDelete,
		Path:        "/api/v1/guilds/{guild_id}/users/wom/{wom_id}",
		Summary:     "Delete a user by WOM ID",
		Tags:        []string{"User"},
	}, s.RemoveUserByWom)
}
