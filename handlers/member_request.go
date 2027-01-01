package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"tectonic-api/actor"
	"tectonic-api/database"
	"tectonic-api/models"

	"github.com/jackc/pgx/v5"
)

// Member requests (#114). A member's PB, split, CA or achievement submission
// waits here for a moderator. Its points are fixed when it is made, and
// approving does the real write (record, points, CA or achievement) in the
// same action that resolves the request, so history links the two.

type CreateRequestInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Body    models.CreateRequestBody
}
type RequestOutput struct {
	Body models.MemberRequest
}

// CreateRequest checks the submission and saves it as pending, with the points
// it would give worked out now.
func (s *Server) CreateRequest(ctx context.Context, input *CreateRequestInput) (*RequestOutput, error) {
	b := input.Body
	guildID := input.GuildID
	q := s.q(ctx)
	userIDs := models.SnowflakesToStrings(b.UserIDs)
	if len(slices.Compact(slices.Sorted(slices.Values(userIDs)))) != len(userIDs) {
		return nil, models.NewTectonicError(models.ERROR_VALIDATION_FAILED)
	}

	if _, err := q.GetGuild(ctx, guildID); err != nil {
		return nil, s.notFoundOr(ctx, err, models.ERROR_GUILD_NOT_FOUND)
	}
	members, err := q.GetUsersById(ctx, database.GetUsersByIdParams{GuildID: guildID, UserIds: userIDs})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if len(members) != len(userIDs) {
		return nil, models.NewTectonicError(models.ERROR_USER_NOT_FOUND)
	}

	params := database.CreateMemberRequestParams{
		GuildID:     guildID,
		Kind:        b.Kind,
		SubmitterID: userIDs[0],
		UserIds:     userIDs,
	}
	switch b.Kind {
	case models.RequestKindPB:
		boss, err := s.bossInfo(ctx, b.BossName)
		if err != nil {
			return nil, err
		}
		if err := checkTeamSize(boss, len(userIDs)); err != nil {
			return nil, err
		}
		// A guild without a clan_pb source gives no points for a PB.
		points, err := q.GetPointsValue(ctx, database.GetPointsValueParams{Event: clanPBSource, GuildID: guildID})
		if ei := database.ClassifyError(err); ei != nil && !(ei.Recoverable && ei.Code == "P0002") {
			return nil, s.dbError(ctx, *ei)
		}
		value := int32(b.Value)
		params.BossName, params.Value, params.Points = &b.BossName, &value, points
		if points != 0 {
			source := clanPBSource
			params.PointSource = &source
		}

	case models.RequestKindSplit:
		points, err := q.GetPointsValue(ctx, database.GetPointsValueParams{Event: b.PointSource, GuildID: guildID})
		if err != nil {
			return nil, s.notFoundOr(ctx, err, models.ERROR_POINT_SOURCE_NOT_FOUND)
		}
		params.PointSource, params.Points = &b.PointSource, points

	case models.RequestKindCA:
		ca, err := q.GetCombatAchievement(ctx, database.GetCombatAchievementParams{Name: b.CombatAchievement, GuildID: guildID})
		if err != nil {
			return nil, s.notFoundOr(ctx, err, models.ERROR_COMBAT_ACHIEVEMENT_NOT_FOUND)
		}
		points, err := q.GetPointsValue(ctx, database.GetPointsValueParams{Event: ca.PointSource, GuildID: guildID})
		if err != nil {
			return nil, s.notFoundOr(ctx, err, models.ERROR_POINT_SOURCE_NOT_FOUND)
		}
		done, err := q.GetCombatAchievementCompleters(ctx, database.GetCombatAchievementCompletersParams{
			GuildID: guildID, CombatAchievementName: ca.Name, UserIds: userIDs,
		})
		if ei := database.ClassifyError(err); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
		if len(done) == len(userIDs) {
			return nil, models.NewTectonicError(models.ERROR_CA_ALREADY_DONE)
		}
		params.CaName, params.PointSource, params.Points = &ca.Name, &ca.PointSource, points

	case models.RequestKindAchievement:
		if !slices.ContainsFunc(mustAchievements(ctx, q), func(a database.Achievement) bool { return a.Name == b.Achievement }) {
			return nil, models.NewTectonicError(models.ERROR_ACHIEVEMENT_NOT_FOUND)
		}
		has, err := q.UserHasAchievement(ctx, database.UserHasAchievementParams{GuildID: guildID, UserID: userIDs[0], AchievementName: b.Achievement})
		if ei := database.ClassifyError(err); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
		if has {
			return nil, models.NewTectonicError(models.ERROR_USER_ACHIEVEMENT_EXISTS)
		}
		params.AchievementName = &b.Achievement
	}

	m := b.RequestMessage
	params.ChannelID, params.MessageID, params.ScreenshotUrl = m.ChannelID.PtrString(), m.MessageID.PtrString(), m.ScreenshotURL
	params.ModChannelID, params.ModMessageID = m.ModChannelID.PtrString(), m.ModMessageID.PtrString()

	row, err := q.CreateMemberRequest(ctx, params)
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	return s.requestOutput(ctx, row)
}

// mustAchievements lists the achievement catalog; on error it is empty, which
// reads as "not found".
func mustAchievements(ctx context.Context, q *database.Queries) []database.Achievement {
	list, _ := q.GetAchievements(ctx)
	return list
}

type ListRequestsInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Status  string `query:"status" enum:"pending,approved,denied,cancelled,all" default:"pending" doc:"Which requests; pending ones come oldest first, the others newest first"`
	Limit   int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
}
type ListRequestsOutput struct {
	Body []models.MemberRequest
}

func (s *Server) ListRequests(ctx context.Context, input *ListRequestsInput) (*ListRequestsOutput, error) {
	var status *string
	if input.Status != "all" {
		status = &input.Status
	}
	rows, err := s.q(ctx).ListMemberRequests(ctx, database.ListMemberRequestsParams{GuildID: input.GuildID, Status: status, MaxRows: int32(input.Limit)})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	out, err := s.toMemberRequests(ctx, input.GuildID, rows)
	if err != nil {
		return nil, err
	}
	return &ListRequestsOutput{Body: out}, nil
}

type RequestByIDInput struct {
	GuildID   string `path:"guild_id" doc:"Guild Snowflake ID"`
	RequestID int64  `path:"request_id" doc:"Request ID"`
}

func (s *Server) GetRequest(ctx context.Context, input *RequestByIDInput) (*RequestOutput, error) {
	row, err := s.q(ctx).GetMemberRequest(ctx, database.GetMemberRequestParams{GuildID: input.GuildID, RequestID: input.RequestID})
	if err != nil {
		return nil, s.notFoundOr(ctx, err, models.ERROR_REQUEST_NOT_FOUND)
	}
	return s.requestOutput(ctx, row)
}

type SetRequestMessageInput struct {
	GuildID   string `path:"guild_id" doc:"Guild Snowflake ID"`
	RequestID int64  `path:"request_id" doc:"Request ID"`
	Body      models.RequestMessage
}

// SetRequestMessage records where the request was posted on Discord, once the
// client has posted it. Only the refs sent change.
func (s *Server) SetRequestMessage(ctx context.Context, input *SetRequestMessageInput) (*RequestOutput, error) {
	m := input.Body
	row, err := s.q(ctx).SetMemberRequestMessage(ctx, database.SetMemberRequestMessageParams{
		GuildID:       input.GuildID,
		RequestID:     input.RequestID,
		ChannelID:     m.ChannelID.PtrString(),
		MessageID:     m.MessageID.PtrString(),
		ScreenshotUrl: m.ScreenshotURL,
		ModChannelID:  m.ModChannelID.PtrString(),
		ModMessageID:  m.ModMessageID.PtrString(),
	})
	if err != nil {
		return nil, s.notFoundOr(ctx, err, models.ERROR_REQUEST_NOT_FOUND)
	}
	return s.requestOutput(ctx, row)
}

// ApproveRequest resolves the request and gives exactly what it holds: the
// record (and for a new #1, its fixed points), the split's points, the CA and
// its points for every member, or the achievement.
func (s *Server) ApproveRequest(ctx context.Context, input *RequestByIDInput) (*RequestOutput, error) {
	row, err := s.resolveRequest(ctx, input.GuildID, input.RequestID, models.RequestApproved, nil)
	if err != nil {
		return nil, err
	}
	q := s.q(ctx)
	guildID := row.GuildID
	outcome := models.RequestOutcome{PointsGiven: []models.PointsGiven{}}

	// Everyone the write touches must still be a member.
	needed := row.UserIds
	if row.Kind == models.RequestKindSplit || row.Kind == models.RequestKindAchievement {
		needed = row.UserIds[:1]
	}
	members, err := q.GetUsersById(ctx, database.GetUsersByIdParams{GuildID: guildID, UserIds: needed})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if len(members) != len(needed) {
		return nil, models.NewTectonicError(models.ERROR_USER_NOT_FOUND)
	}

	switch row.Kind {
	case models.RequestKindPB:
		ids := make([]models.DiscordSnowflake, len(row.UserIds))
		for i, id := range row.UserIds {
			ids[i] = models.DiscordSnowflake(id)
		}
		rec, err := s.createRecord(ctx, guildID, models.InputRecord{
			Value: int(*row.Value), BossName: *row.BossName, UserIDs: ids, AwardPoints: row.Points != 0,
		}, &row.Points)
		if err != nil {
			return nil, err
		}
		outcome.Record, outcome.PointsGiven = &rec, rec.PointsGiven

	case models.RequestKindSplit:
		if row.Points == 0 {
			break
		}
		outcome.PointsGiven, err = s.giveAwards(ctx, q, guildID, awardLink{PointSource: row.PointSource}, sameAward(row.UserIds[:1], row.Points))
		if err != nil {
			return nil, err
		}

	case models.RequestKindCA:
		// Everyone on it gets the points, also members who had already
		// completed the CA: helping others is worth it too.
		if row.Points != 0 {
			outcome.PointsGiven, err = s.giveAwards(ctx, q, guildID, awardLink{PointSource: row.PointSource}, sameAward(row.UserIds, row.Points))
			if err != nil {
				return nil, err
			}
		}
		err = q.CompleteCombatAchievement(ctx, database.CompleteCombatAchievementParams{
			UserIds: row.UserIds, GuildID: guildID, CombatAchievementName: *row.CaName,
		})
		if ei := database.ClassifyError(err); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}

	case models.RequestKindAchievement:
		err := q.GiveAchievementById(ctx, database.GiveAchievementByIdParams{
			UserID: row.SubmitterID, AchievementName: *row.AchievementName, GuildID: guildID,
		})
		if ei := database.ClassifyError(err); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
	}

	raw, err := json.Marshal(outcome)
	if err != nil {
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}
	if ei := database.ClassifyError(q.SetMemberRequestOutcome(ctx, database.SetMemberRequestOutcomeParams{RequestID: row.RequestID, Outcome: raw})); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	row.Outcome = raw
	return s.requestOutput(ctx, row)
}

type DenyRequestInput struct {
	GuildID   string                  `path:"guild_id" doc:"Guild Snowflake ID"`
	RequestID int64                   `path:"request_id" doc:"Request ID"`
	Body      *models.DenyRequestBody `required:"false"`
}

func (s *Server) DenyRequest(ctx context.Context, input *DenyRequestInput) (*RequestOutput, error) {
	var reason *string
	if input.Body != nil && input.Body.Reason != "" {
		reason = &input.Body.Reason
		if ei := database.ClassifyError(s.setActionReason(ctx, input.Body.Reason)); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
	}
	row, err := s.resolveRequest(ctx, input.GuildID, input.RequestID, models.RequestDenied, reason)
	if err != nil {
		return nil, err
	}
	return s.requestOutput(ctx, row)
}

// resolveRequest claims a pending request for the request's actor. One that
// exists but isn't pending any more is ERROR_REQUEST_RESOLVED.
func (s *Server) resolveRequest(ctx context.Context, guildID string, requestID int64, status string, reason *string) (database.MemberRequest, error) {
	a := actor.From(ctx)
	q := s.q(ctx)
	row, err := q.ResolveMemberRequest(ctx, database.ResolveMemberRequestParams{
		GuildID:        guildID,
		RequestID:      requestID,
		Status:         status,
		ResolvedByID:   &a.ID,
		ResolvedByName: &a.Name,
		DenyReason:     reason,
	})
	if err == nil {
		return row, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return row, s.notFoundOr(ctx, err, models.ERROR_REQUEST_NOT_FOUND)
	}
	if _, err := q.GetMemberRequest(ctx, database.GetMemberRequestParams{GuildID: guildID, RequestID: requestID}); err != nil {
		return row, s.notFoundOr(ctx, err, models.ERROR_REQUEST_NOT_FOUND)
	}
	return row, models.NewTectonicError(models.ERROR_REQUEST_RESOLVED)
}

func (s *Server) requestOutput(ctx context.Context, row database.MemberRequest) (*RequestOutput, error) {
	out, err := s.toMemberRequests(ctx, row.GuildID, []database.MemberRequest{row})
	if err != nil {
		return nil, err
	}
	return &RequestOutput{Body: out[0]}, nil
}

// toMemberRequests adds each member's current points and whether approving
// would award them.
func (s *Server) toMemberRequests(ctx context.Context, guildID string, rows []database.MemberRequest) ([]models.MemberRequest, error) {
	var ids []string
	for _, r := range rows {
		for _, id := range r.UserIds {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	points := map[string]int32{}
	if len(ids) > 0 {
		users, err := s.q(ctx).GetUsersPoints(ctx, database.GetUsersPointsParams{GuildID: guildID, UserIds: ids})
		if ei := database.ClassifyError(err); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
		for _, u := range users {
			points[u.UserID] = u.Points
		}
	}

	out := make([]models.MemberRequest, 0, len(rows))
	for _, r := range rows {
		m := models.MemberRequest{
			RequestID:         r.RequestID,
			GuildID:           r.GuildID,
			Kind:              r.Kind,
			Status:            r.Status,
			SubmitterID:       r.SubmitterID,
			UserIDs:           r.UserIds,
			Points:            int(r.Points),
			PointSource:       r.PointSource,
			BossName:          r.BossName,
			CombatAchievement: r.CaName,
			Achievement:       r.AchievementName,
			ChannelID:         r.ChannelID,
			MessageID:         r.MessageID,
			ScreenshotURL:     r.ScreenshotUrl,
			ModChannelID:      r.ModChannelID,
			ModMessageID:      r.ModMessageID,
			CreatedAt:         r.CreatedAt.Time,
			ResolvedByID:      r.ResolvedByID,
			ResolvedByName:    r.ResolvedByName,
			ResolvedAction:    r.ResolvedAction,
			DenyReason:        r.DenyReason,
			Members:           make([]models.RequestMember, 0, len(r.UserIds)),
		}
		if r.Value != nil {
			v := int(*r.Value)
			m.Value = &v
		}
		if r.ResolvedAt.Valid {
			t := r.ResolvedAt.Time
			m.ResolvedAt = &t
		}
		if len(r.Outcome) > 0 {
			var o models.RequestOutcome
			if err := json.Unmarshal(r.Outcome, &o); err == nil {
				m.Outcome = &o
			}
		}

		// Who approving awards: a split only the submitter, a PB or CA the
		// whole team, an achievement nobody. Once resolved, who actually got
		// points (nobody, unless approved).
		awarded := map[string]bool{}
		switch {
		case r.Status != models.RequestPending:
			if m.Outcome != nil {
				for _, g := range m.Outcome.PointsGiven {
					awarded[g.UserID] = true
				}
			}
		case r.Kind == models.RequestKindSplit:
			awarded[r.SubmitterID] = true
		case r.Kind == models.RequestKindPB, r.Kind == models.RequestKindCA:
			for _, id := range r.UserIds {
				awarded[id] = true
			}
		}

		for _, id := range r.UserIds {
			rm := models.RequestMember{UserID: id, Awarded: awarded[id] && r.Points != 0}
			if p, ok := points[id]; ok {
				rm.Points = &p
			}
			m.Members = append(m.Members, rm)
		}
		out = append(out, m)
	}
	return out, nil
}

// notFoundOr maps "no rows" to the given not-found error and anything else to
// a database error.
func (s *Server) notFoundOr(ctx context.Context, err error, notFound models.APIV1ErrorCode) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return models.NewTectonicError(notFound)
	}
	if ei := database.ClassifyError(err); ei != nil {
		if ei.Recoverable && ei.Code == "P0002" {
			return models.NewTectonicError(notFound)
		}
		return s.dbError(ctx, *ei)
	}
	return nil
}
