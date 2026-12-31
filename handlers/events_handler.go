package handlers

import (
	"context"
	"fmt"
	"time"

	"tectonic-api/database"
	"tectonic-api/logging"
	"tectonic-api/models"
	"tectonic-api/utils"
)

type GetEventsInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
}
type GetEventsOutput struct {
	Body []database.Event
}

func (s *Server) GetEvents(ctx context.Context, input *GetEventsInput) (*GetEventsOutput, error) {
	events, ei := database.WrapQuery(s.q(ctx).GetGuildEvents, ctx, input.GuildID)
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if len(events) == 0 {
		return &GetEventsOutput{Body: []database.Event{}}, nil
	}
	return &GetEventsOutput{Body: events}, nil
}

type GetDetailedEventInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	EventID string `path:"event_id" doc:"Event WOM ID"`
}
type GetDetailedEventOutput struct {
	Body models.DetailedEvent
}

func (s *Server) GetDetailedEvent(ctx context.Context, input *GetDetailedEventInput) (*GetDetailedEventOutput, error) {
	events, ei := database.WrapQuery(s.q(ctx).GetEventParticipation, ctx, input.EventID)
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	res := models.DetailedEvent{
		Participations: utils.MapField(events, func(p database.GetEventParticipationRow) models.EventParticipation {
			return models.EventParticipation{
				UserId:    p.UserID,
				Placement: int(p.Placement),
			}
		}),
	}
	return &GetDetailedEventOutput{Body: res}, nil
}

type RegisterEventInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Body    models.InputEvent
}

func (s *Server) RegisterEvent(ctx context.Context, input *RegisterEventInput) (*struct{}, error) {
	if input.Body.PositionCutoff == 0 {
		input.Body.PositionCutoff = 3
	}

	c, err := s.womClient.GetCompetition(input.Body.EventID)
	if err != nil {
		return nil, s.womError(err, models.ERROR_WOM_COMPETITION_NOT_FOUND)
	}

	tx, err := s.beginTx(ctx)
	if err != nil {
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}
	defer tx.Rollback(ctx)

	solo := c.Type != "team"

	if len(input.Body.TeamNames) > 0 {
		input.Body.PositionCutoff = len(input.Body.TeamNames)
	}

	q := s.q(ctx).WithTx(tx)
	ei := database.WrapExec(q.CreateEvent, ctx, database.CreateEventParams{
		Name:           c.Title,
		WomID:          fmt.Sprintf("%d", c.ID),
		GuildID:        input.GuildID,
		PositionCutoff: int16(input.Body.PositionCutoff),
		Solo:           solo,
	})
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	if c.Type == "classic" {
		// Top PositionCutoff players win. This was a fixed [0:3], which
		// ignored the cutoff and panicked with fewer than 3 participants.
		winners := utils.MapField(c.Participations, func(p models.Participations) string {
			return fmt.Sprintf("%d", p.PlayerID)
		})
		winners = winners[:min(input.Body.PositionCutoff, len(winners))]

		ei = database.WrapExec(q.InsertEventParticipants, ctx, database.InsertEventParticipantsParams{
			ParticipantIds: winners,
			GuildID:        input.GuildID,
			WomID:          fmt.Sprintf("%d", c.ID),
		})
		if ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
	} else if c.Type == "team" && len(input.Body.TeamNames) != 0 {
		posMap := make(map[string]int32)
		for i := range input.Body.TeamNames {
			posMap[input.Body.TeamNames[i]] = int32(i + 1)
		}

		var ids []string
		var positions []int32
		for _, participation := range c.Participations {
			if position, ok := posMap[participation.TeamName]; ok {
				ids = append(ids, fmt.Sprintf("%d", participation.PlayerID))
				positions = append(positions, position)
			}
		}

		if len(ids) > 0 {
			ei = database.WrapExec(q.InsertEventTeams, ctx, database.InsertEventTeamsParams{
				ParticipantIds:        ids,
				ParticipantPlacements: positions,
				GuildID:               input.GuildID,
				WomID:                 fmt.Sprintf("%d", c.ID),
			})
			if ei != nil {
				return nil, s.dbError(ctx, *ei)
			}
		}
	} else {
		return nil, models.NewTectonicError(models.ERROR_WRONG_BODY)
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}
	return nil, nil
}

type RegisterLegacyEventInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Body    models.InputLegacyEvent
}

func (s *Server) RegisterLegacyEvent(ctx context.Context, input *RegisterLegacyEventInput) (*struct{}, error) {
	// Generate a synthetic event ID
	eventID := fmt.Sprintf("legacy_%d", time.Now().Unix())

	tx, err := s.beginTx(ctx)
	if err != nil {
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}
	defer tx.Rollback(ctx)

	q := s.q(ctx).WithTx(tx)

	// Create the event
	ei := database.WrapExec(q.CreateEvent, ctx, database.CreateEventParams{
		Name:           input.Body.Name,
		WomID:          eventID,
		GuildID:        input.GuildID,
		PositionCutoff: int16(len(input.Body.UserIDs)),
		Solo:           false,
	})
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	// All participants get placement = 1 (all winners)
	placements := make([]int32, len(input.Body.UserIDs))
	for i := range placements {
		placements[i] = 1
	}

	ei = database.WrapExec(q.InsertLegacyEventParticipants, ctx, database.InsertLegacyEventParticipantsParams{
		UserIds:    input.Body.UserIDs,
		Placements: placements,
		GuildID:    input.GuildID,
		EventID:    eventID,
	})
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}
	return nil, nil
}

type DeleteEventInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	EventID string `path:"event_id" doc:"Event WOM ID"`
}

func (s *Server) DeleteEvent(ctx context.Context, input *DeleteEventInput) (*struct{}, error) {
	rows, ei := database.WrapQuery(s.q(ctx).DeleteEvent, ctx, database.DeleteEventParams{
		EventID: input.EventID,
		GuildID: input.GuildID,
	})
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if rows == 0 {
		return nil, models.NewTectonicError(models.ERROR_EVENT_NOT_FOUND)
	}
	return nil, nil
}

type UpdateEventBody struct {
	Name           *string `json:"name,omitempty" minLength:"1" maxLength:"64"`
	PositionCutoff *int16  `json:"position_cutoff,omitempty" minimum:"1" maximum:"3"`
	Solo           *bool   `json:"solo,omitempty"`
}

type UpdateEventInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	EventID string `path:"event_id" doc:"Event WOM ID"`
	Body    UpdateEventBody
}

func (s *Server) UpdateEvent(ctx context.Context, input *UpdateEventInput) (*struct{}, error) {
	tx, err := s.beginTx(ctx)
	if err != nil {
		logging.From(ctx).Error("Error creating transaction", "error", err)
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}

	defer tx.Rollback(ctx)

	q := s.q(ctx).WithTx(tx)

	_, err = q.UpdateEvent(ctx, database.UpdateEventParams{
		Name:           input.Body.Name,
		PositionCutoff: input.Body.PositionCutoff,
		Solo:           input.Body.Solo,
		GuildID:        input.GuildID,
		WomID:          input.EventID,
	})

	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}
	return nil, nil
}
