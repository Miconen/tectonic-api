package handlers

import (
	"context"
	"errors"

	"tectonic-api/database"
	"tectonic-api/models"

	"github.com/jackc/pgx/v5"
)

// Every way of giving points goes through giveAwards: it writes one point award
// per member (ADR 0001, #121), and the point_award triggers add each amount to
// users.points in the same statement. users.points can't be written directly.

// award is points for one member.
type award struct {
	UserID string
	Amount int32
}

// awardLink is what the awards are for: a point source, and the one-time
// payout (event or Wise Old Man competition) they belong to, if any. A member
// gets at most one award per event and one per competition; a second is a
// ERROR_POINTS_ALREADY_GIVEN conflict.
type awardLink struct {
	PointSource   *string
	EventID       *string
	CompetitionID *int32
}

// giveAwards writes the awards and returns each awarded member's new total, in
// the order given. Users who aren't members of the guild are skipped, and a
// user listed twice is awarded once (the first amount).
func (s *Server) giveAwards(ctx context.Context, q *database.Queries, guildID string, link awardLink, awards []award) ([]models.PointsGiven, error) {
	seen := make(map[string]bool, len(awards))
	params := database.InsertPointAwardsParams{
		GuildID:          guildID,
		PointSource:      link.PointSource,
		EventID:          link.EventID,
		WomCompetitionID: link.CompetitionID,
	}
	for _, a := range awards {
		if seen[a.UserID] {
			continue
		}
		seen[a.UserID] = true
		params.UserIds = append(params.UserIds, a.UserID)
		params.Amounts = append(params.Amounts, a.Amount)
	}
	if len(params.UserIds) == 0 {
		return []models.PointsGiven{}, nil
	}

	inserted, err := q.InsertPointAwards(ctx, params)
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if len(inserted) == 0 {
		return []models.PointsGiven{}, nil
	}

	given := make(map[string]int32, len(inserted))
	ids := make([]string, len(inserted))
	for i, a := range inserted {
		given[a.UserID] = a.Amount
		ids[i] = a.UserID
	}
	totals, err := q.GetUsersPoints(ctx, database.GetUsersPointsParams{GuildID: guildID, UserIds: ids})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	total := make(map[string]int32, len(totals))
	for _, u := range totals {
		total[u.UserID] = u.Points
	}

	out := make([]models.PointsGiven, 0, len(inserted))
	for _, id := range params.UserIds {
		if amount, ok := given[id]; ok {
			out = append(out, models.PointsGiven{UserID: id, GuildID: guildID, Points: total[id], GivenPoints: amount})
		}
	}
	return out, nil
}

// giveSourceAwards gives every listed member the point source's value.
func (s *Server) giveSourceAwards(ctx context.Context, q *database.Queries, guildID, source string, link awardLink, userIDs []string) ([]models.PointsGiven, error) {
	points, err := q.GetPointsValue(ctx, database.GetPointsValueParams{Event: source, GuildID: guildID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.NewTectonicError(models.ERROR_POINT_SOURCE_NOT_FOUND)
	}
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	link.PointSource = &source
	return s.giveAwards(ctx, q, guildID, link, sameAward(userIDs, points))
}

func sameAward(userIDs []string, amount int32) []award {
	out := make([]award, len(userIDs))
	for i, id := range userIDs {
		out[i] = award{UserID: id, Amount: amount}
	}
	return out
}
