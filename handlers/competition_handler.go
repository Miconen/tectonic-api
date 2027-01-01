package handlers

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"tectonic-api/database"
	"tectonic-api/models"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
)

// The website's points builder: list the guild's Wise Old Man competitions,
// preview what a rule would give for one, then give it.

type ListCompetitionsInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Limit   int    `query:"limit" default:"3" minimum:"1" maximum:"50" doc:"How many competitions to return"`
	Offset  int    `query:"offset" default:"0" minimum:"0" doc:"How many of the newest to skip, for showing older ones"`
}
type ListCompetitionsOutput struct {
	Body models.CompetitionList
}

// ListCompetitions lists the guild's WOM group competitions, newest start
// first. WOM returns them all at once, so the page is cut here.
func (s *Server) ListCompetitions(ctx context.Context, input *ListCompetitionsInput) (*ListCompetitionsOutput, error) {
	guild, err := s.guild(ctx, input.GuildID)
	if err != nil {
		return nil, err
	}
	if guild.WomGroupID == nil {
		return nil, models.NewTectonicError(models.ERROR_GUILD_WOM_GROUP_NOT_SET)
	}

	all, err := s.womClient.GetGroupCompetitions(int(*guild.WomGroupID))
	if err != nil {
		return nil, s.womError(err, models.ERROR_WOM_GROUP_NOT_FOUND)
	}
	slices.SortFunc(all, func(a, b models.WomCompetition) int {
		if c := b.StartsAt.Compare(a.StartsAt); c != 0 {
			return c
		}
		return b.ID - a.ID
	})

	now := time.Now()
	out := models.CompetitionList{GroupID: int(*guild.WomGroupID), Total: len(all), Competitions: []models.Competition{}}
	for _, c := range all[min(input.Offset, len(all)):min(input.Offset+input.Limit, len(all))] {
		out.Competitions = append(out.Competitions, toCompetition(c, now))
	}
	return &ListCompetitionsOutput{Body: out}, nil
}

type CompetitionPayoutInput struct {
	GuildID       string `path:"guild_id" doc:"Guild Snowflake ID"`
	CompetitionID int    `path:"competition_id" doc:"WOM Competition ID"`
	Body          models.PayoutRule
}
type CompetitionPayoutOutput struct {
	Body models.Payout
}

// PreviewCompetitionPayout says what a rule would give for a competition,
// without writing anything. Allowed before the competition has finished.
func (s *Server) PreviewCompetitionPayout(ctx context.Context, input *CompetitionPayoutInput) (*CompetitionPayoutOutput, error) {
	rule, err := payoutRuleFrom(input.Body)
	if err != nil {
		return nil, err
	}
	if _, err := s.guild(ctx, input.GuildID); err != nil {
		return nil, err
	}
	_, out, err := s.previewPayout(ctx, input.GuildID, input.CompetitionID, rule)
	if err != nil {
		return nil, err
	}
	return &CompetitionPayoutOutput{Body: out}, nil
}

// GiveCompetitionPayout gives what the rule works out for a finished
// competition: one point award per member, tied to the competition, under one
// action holding the reason. A competition is paid once; giving again is
// ERROR_POINTS_ALREADY_GIVEN, even with a different rule.
func (s *Server) GiveCompetitionPayout(ctx context.Context, input *CompetitionPayoutInput) (*CompetitionPayoutOutput, error) {
	rule, err := payoutRuleFrom(input.Body)
	if err != nil {
		return nil, err
	}
	if _, err := s.guild(ctx, input.GuildID); err != nil {
		return nil, err
	}
	_, out, err := s.previewPayout(ctx, input.GuildID, input.CompetitionID, rule)
	if err != nil {
		return nil, err
	}
	if out.Competition.Status != models.CompetitionFinished {
		return nil, models.NewTectonicError(models.ERROR_WOM_COMPETITION_NOT_FINISHED)
	}
	if out.AlreadyPaid {
		return nil, models.NewTectonicError(models.ERROR_POINTS_ALREADY_GIVEN)
	}

	competitionID := int32(input.CompetitionID)
	if _, err := s.giveAwards(ctx, s.q(ctx), input.GuildID, awardLink{CompetitionID: &competitionID}, payoutAwards(out.Rows)); err != nil {
		return nil, err
	}
	if input.Body.Reason != "" {
		if ei := database.ClassifyError(s.setActionReason(ctx, input.Body.Reason)); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
	}
	actionID, err := s.currentAction(ctx)
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	out.ActionID = &actionID
	return &CompetitionPayoutOutput{Body: out}, nil
}

// payoutRuleFrom checks a request's rule and turns it into a payoutRule.
func payoutRuleFrom(in models.PayoutRule) (payoutRule, error) {
	rule := payoutRule{Placements: in.Placements, Exclude: map[string]bool{}}
	for i, p := range in.Placements {
		if p < 0 {
			return rule, huma.Error422UnprocessableEntity("placements can't be negative", &huma.ErrorDetail{
				Location: "body.placements[" + strconv.Itoa(i) + "]", Message: "must be at least 0", Value: p,
			})
		}
	}
	for _, t := range in.Tiers {
		rule.Tiers = append(rule.Tiers, payoutTier{Points: t.Points, MinGained: t.MinGained})
	}
	for _, id := range in.ExcludeUserIDs {
		rule.Exclude[string(id)] = true
	}
	return rule, nil
}

// previewPayout fetches the competition and works out the rule's payout.
func (s *Server) previewPayout(ctx context.Context, guildID string, competitionID int, rule payoutRule) (models.WomCompetition, models.Payout, error) {
	c, err := s.womClient.GetCompetition(competitionID)
	if err != nil {
		return c, models.Payout{}, s.womError(err, models.ERROR_WOM_COMPETITION_NOT_FOUND)
	}

	accounts := make([]payoutAccount, len(c.Participations))
	womIDs := make([]string, len(c.Participations))
	for i, p := range c.Participations {
		accounts[i] = payoutAccount{WomID: p.PlayerID, RSN: p.Player.DisplayName, Gained: p.Progress.Gained}
		womIDs[i] = strconv.Itoa(p.PlayerID)
	}

	linked, err := s.q(ctx).GetGuildMembersByWom(ctx, database.GetGuildMembersByWomParams{GuildID: guildID, WomIds: womIDs})
	if ei := database.ClassifyError(err); ei != nil {
		return c, models.Payout{}, s.dbError(ctx, *ei)
	}
	members := make(map[int]string, len(linked))
	for _, l := range linked {
		if id, err := strconv.Atoi(l.WomID); err == nil {
			members[id] = l.UserID
		}
	}

	awards, err := s.q(ctx).GetCompetitionAwards(ctx, database.GetCompetitionAwardsParams{GuildID: guildID, WomCompetitionID: ptr(int32(competitionID))})
	if ei := database.ClassifyError(err); ei != nil {
		return c, models.Payout{}, s.dbError(ctx, *ei)
	}
	paid := make(map[string]bool, len(awards))
	for _, a := range awards {
		paid[a.UserID] = true
	}

	rows, totals := computePayout(rule, accounts, members, paid)
	return c, models.Payout{
		Competition: toCompetition(c, time.Now()),
		AlreadyPaid: len(awards) > 0,
		Rows:        rows,
		Totals:      totals,
	}, nil
}

// payoutAwards is one award per awarded member with a non-zero total.
func payoutAwards(rows []models.PayoutRow) []award {
	var out []award
	for _, r := range rows {
		if r.Status == models.PayoutAwarded && r.Total != 0 {
			out = append(out, award{UserID: *r.UserID, Amount: int32(r.Total)})
		}
	}
	return out
}

// guild returns the guild, or a not-found error.
func (s *Server) guild(ctx context.Context, guildID string) (database.GetGuildRow, error) {
	g, err := s.q(ctx).GetGuild(ctx, guildID)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, models.NewTectonicError(models.ERROR_GUILD_NOT_FOUND)
	}
	if ei := database.ClassifyError(err); ei != nil {
		return g, s.dbError(ctx, *ei)
	}
	return g, nil
}

func ptr[T any](v T) *T { return &v }
