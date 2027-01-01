package routes

import (
	"net/http"

	"tectonic-api/handlers"

	"github.com/danielgtaylor/huma/v2"
)

func RegisterWomRoutes(api huma.API, s *handlers.Server) {
	register(api, s, huma.Operation{
		OperationID: "end-competition",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/wom/competition/{competition_id}/cutoff/{cutoff}",
		Summary:     "Handle WOM competition end",
		Tags:        []string{"WOM"},
	}, s.EndCompetition)

	register(api, s, huma.Operation{
		OperationID: "list-competitions",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/wom/competitions",
		Summary:     "List the guild's WOM group competitions",
		Description: "Newest start first, paged with limit and offset. Needs the guild's wom_group_id (409 with code 1039 if unset). " +
			"unit is what gained counts: xp for skills, hours for ehp/ehb, kc for everything else (bosses and activities).",
		Tags: []string{"WOM"},
	}, s.ListCompetitions)

	registerRead(api, huma.Operation{
		OperationID: "preview-competition-payout",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/wom/competitions/{competition_id}/payout/preview",
		Summary:     "Preview the points a rule gives for a competition",
		Description: "Writes nothing. A member gets the best-paying tier they reach (gained strictly over min_gained; null min_gained means over 0), " +
			"plus a placement bonus by standing among eligible members. A member's accounts count once, with their best gain.",
		Tags: []string{"WOM", "Points"},
	}, s.PreviewCompetitionPayout)

	register(api, s, huma.Operation{
		OperationID: "give-competition-payout",
		Method:      http.MethodPost,
		Path:        "/api/v1/guilds/{guild_id}/wom/competitions/{competition_id}/payout",
		Summary:     "Give the points a rule gives for a competition",
		Description: "Same rule and response as the preview. One action (with the reason) and one point award per member. " +
			"The competition must have finished (409, code 1040), and is paid once: giving again is 409 (code 1038).",
		Tags: []string{"WOM", "Points"},
	}, s.GiveCompetitionPayout)

	register(api, s, huma.Operation{
		OperationID: "competition-winners",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/wom/winners/{competition_id}",
		Summary:     "Get competition winners",
		Tags:        []string{"WOM"},
	}, s.CompetitionWinners)

	register(api, s, huma.Operation{
		OperationID: "competition-team-position",
		Method:      http.MethodGet,
		Path:        "/api/v1/guilds/{guild_id}/wom/winners/{competition_id}/team/{team}",
		Summary:     "Get competition winners by team name",
		Tags:        []string{"WOM"},
	}, s.CompetitionTeamPosition)
}
