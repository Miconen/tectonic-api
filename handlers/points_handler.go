package handlers

import (
	"context"
	"slices"
	"strings"

	"tectonic-api/database"
	"tectonic-api/models"

	"github.com/danielgtaylor/huma/v2"
)

type UpdatePointsInput struct {
	GuildID    string `path:"guild_id" doc:"Guild Snowflake ID"`
	UserIDs    string `path:"user_ids" doc:"Comma-separated User Snowflake IDs"`
	PointEvent string `path:"point_event" doc:"Point event name"`
}
type UpdatePointsOutput struct {
	Body []models.PointsGiven
}

func (s *Server) UpdatePoints(ctx context.Context, input *UpdatePointsInput) (*UpdatePointsOutput, error) {
	user, err := s.giveSourceAwards(ctx, s.q(ctx), input.GuildID, input.PointEvent, awardLink{}, strings.Split(input.UserIDs, ","))
	if err != nil {
		return nil, err
	}

	// No member matched: kept as "point source not found", which clients read
	// as "not activated".
	if len(user) == 0 {
		return nil, models.NewTectonicError(models.ERROR_POINT_SOURCE_NOT_FOUND)
	}
	return &UpdatePointsOutput{Body: user}, nil
}

type UpdatePointsCustomInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	UserIDs string `path:"user_ids" doc:"Comma-separated User Snowflake IDs"`
	Points  int    `path:"points" doc:"Points to add"`
}
type UpdatePointsCustomOutput struct {
	Body []models.PointsGiven
}

func (s *Server) UpdatePointsCustom(ctx context.Context, input *UpdatePointsCustomInput) (*UpdatePointsCustomOutput, error) {
	user, err := s.giveAwards(ctx, s.q(ctx), input.GuildID, awardLink{}, sameAward(strings.Split(input.UserIDs, ","), int32(input.Points)))
	if err != nil {
		return nil, err
	}

	if len(user) == 0 {
		return nil, models.NewTectonicError(models.ERROR_POINT_SOURCE_NOT_FOUND)
	}
	return &UpdatePointsCustomOutput{Body: user}, nil
}

type GiveCustomAwardInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Body    models.CustomAwardBody
}
type GiveCustomAwardOutput struct {
	Body models.CustomAward
}

// GiveCustomAward gives the same points to every listed member under one
// action holding the reason: for members picked by hand or by Discord role,
// resolved by the client. Listed users who aren't members are skipped.
func (s *Server) GiveCustomAward(ctx context.Context, input *GiveCustomAwardInput) (*GiveCustomAwardOutput, error) {
	if input.Body.Points == 0 {
		return nil, huma.Error422UnprocessableEntity("points can't be 0", &huma.ErrorDetail{
			Location: "body.points", Message: "must not be 0", Value: 0,
		})
	}
	userIDs := models.SnowflakesToStrings(input.Body.UserIDs)
	given, err := s.giveAwards(ctx, s.q(ctx), input.GuildID, awardLink{}, sameAward(userIDs, int32(input.Body.Points)))
	if err != nil {
		return nil, err
	}
	if len(given) == 0 {
		return nil, models.NewTectonicError(models.ERROR_USER_NOT_FOUND)
	}
	if ei := database.ClassifyError(s.setActionReason(ctx, input.Body.Reason)); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	actionID, err := s.currentAction(ctx)
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	awarded := make(map[string]bool, len(given))
	for _, g := range given {
		awarded[g.UserID] = true
	}
	out := models.CustomAward{ActionID: actionID, Awards: given, SkippedUserIDs: []string{}}
	for _, id := range userIDs {
		if !awarded[id] && !slices.Contains(out.SkippedUserIDs, id) {
			out.SkippedUserIDs = append(out.SkippedUserIDs, id)
		}
	}
	return &GiveCustomAwardOutput{Body: out}, nil
}

type GetPointSourcesInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
}
type GetPointSourcesOutput struct {
	Body []database.GetGuildPointSourcesRow
}

func (s *Server) GetPointSources(ctx context.Context, input *GetPointSourcesInput) (*GetPointSourcesOutput, error) {
	events, ei := database.WrapQuery(s.q(ctx).GetGuildPointSources, ctx, input.GuildID)
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	return &GetPointSourcesOutput{Body: events}, nil
}

type UpdateGuildPointSourceInput struct {
	GuildID     string `path:"guild_id" doc:"Guild Snowflake ID"`
	PointSource string `path:"point_source" doc:"Point source name"`
	Points      int    `path:"points" doc:"New point value"`
}

func (s *Server) UpdateGuildPointSource(ctx context.Context, input *UpdateGuildPointSourceInput) (*struct{}, error) {
	params := database.UpdateGuildPointSourceParams{
		Points:      int32(input.Points),
		GuildID:     input.GuildID,
		PointSource: input.PointSource,
	}

	rowsAf, err := s.q(ctx).UpdateGuildPointSource(ctx, params)
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	if rowsAf == 0 {
		return nil, models.NewTectonicError(models.ERROR_POINT_SOURCE_NOT_FOUND)
	}
	return nil, nil
}
