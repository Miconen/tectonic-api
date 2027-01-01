package handlers

import (
	"context"
	"errors"
	"strconv"

	"tectonic-api/database"
	"tectonic-api/logging"
	"tectonic-api/models"

	"github.com/jackc/pgx/v5"
)

type CompetitionResponse struct {
	Title            string                `json:"title"`
	ParticipantCount int                   `json:"participant_count"`
	Participants     []models.DetailedUser `json:"participants"`
	Accounts         []models.UserRsn      `json:"accounts"`
	Cutoff           int                   `json:"cutoff"`
	PointsGiven      int                   `json:"points_given"`
}

type EndCompetitionInput struct {
	GuildID       string `path:"guild_id" doc:"Guild Snowflake ID"`
	CompetitionID int    `path:"competition_id" doc:"WOM Competition ID"`
	Cutoff        int    `path:"cutoff" doc:"Minimum score cutoff"`
}

type EndCompetitionOutput struct {
	Body CompetitionResponse
}

// EndCompetition gives the guild's event_participation points to every member
// who gained at least the cutoff in the competition. It is the points
// builder's payout with one inclusive tier and no placements, tied to the
// point source; a competition is paid once, so a second call is
// ERROR_POINTS_ALREADY_GIVEN.
func (s *Server) EndCompetition(
	ctx context.Context,
	input *EndCompetitionInput,
) (*EndCompetitionOutput, error) {
	q := s.q(ctx)
	points, err := q.GetPointsValue(ctx, database.GetPointsValueParams{Event: participationSource, GuildID: input.GuildID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.NewTectonicError(models.ERROR_POINT_SOURCE_NOT_FOUND)
	}
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	cutoff := float64(input.Cutoff)
	rule := payoutRule{Tiers: []payoutTier{{Points: int(points), MinGained: &cutoff, Inclusive: true}}}
	competition, payout, err := s.previewPayout(ctx, input.GuildID, input.CompetitionID, rule)
	if err != nil {
		return nil, err
	}

	res := CompetitionResponse{
		Title:            competition.Title,
		ParticipantCount: competition.ParticipantCount,
		Participants:     []models.DetailedUser{},
		Accounts:         []models.UserRsn{},
		Cutoff:           input.Cutoff,
	}
	for _, r := range payout.Rows {
		if r.Gained >= cutoff {
			res.Accounts = append(res.Accounts, models.UserRsn{RSN: r.RSN, WomId: strconv.Itoa(r.WomPlayerID)})
		}
	}
	if payout.AlreadyPaid {
		return nil, models.NewTectonicError(models.ERROR_POINTS_ALREADY_GIVEN)
	}
	awards := payoutAwards(payout.Rows)
	if len(awards) == 0 {
		return &EndCompetitionOutput{Body: res}, nil
	}

	source := participationSource
	competitionID := int32(input.CompetitionID)
	given, err := s.giveAwards(ctx, q, input.GuildID, awardLink{PointSource: &source, CompetitionID: &competitionID}, awards)
	if err != nil {
		return nil, err
	}
	if len(given) == 0 {
		logging.From(ctx).Info("no activated users found in competition", "guild_id", input.GuildID, "competition_id", input.CompetitionID)
		return &EndCompetitionOutput{Body: res}, nil
	}

	userIDs := make([]string, len(given))
	for i, g := range given {
		userIDs[i] = g.UserID
	}
	users, ei := s.getDetailedUsers(ctx, userIDs, input.GuildID)
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	res.Participants = users
	res.PointsGiven = int(given[0].GivenPoints)
	return &EndCompetitionOutput{Body: res}, nil
}

// participationSource is the point source the cutoff endpoint gives.
const participationSource = "event_participation"

type CompetitionWinnersInput struct {
	GuildID       string `path:"guild_id" doc:"Guild Snowflake ID"`
	CompetitionID string `path:"competition_id" doc:"WOM Competition ID"`
}
type CompetitionWinnersOutput struct {
	Body any
}

func (s *Server) CompetitionWinners(ctx context.Context, input *CompetitionWinnersInput) (*CompetitionWinnersOutput, error) {
	// TODO: implement
	return nil, nil
}

type CompetitionTeamPositionInput struct {
	GuildID       string `path:"guild_id" doc:"Guild Snowflake ID"`
	CompetitionID string `path:"competition_id" doc:"WOM Competition ID"`
	Team          string `path:"team" doc:"Team name"`
}
type CompetitionTeamPositionOutput struct {
	Body any
}

func (s *Server) CompetitionTeamPosition(ctx context.Context, input *CompetitionTeamPositionInput) (*CompetitionTeamPositionOutput, error) {
	// TODO: implement
	return nil, nil
}
