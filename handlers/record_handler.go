package handlers

import (
	"context"
	"time"

	"tectonic-api/database"
	"tectonic-api/logging"
	"tectonic-api/models"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgtype"
)

type GetGuildRecordsInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
}
type GetGuildRecordsOutput struct {
	Body models.GuildResponse
}

func (s *Server) GetGuildRecords(ctx context.Context, input *GetGuildRecordsInput) (*GetGuildRecordsOutput, error) {
	row, err := s.q(ctx).GetDetailedGuild(ctx, input.GuildID)
	if ei := database.ClassifyError(err); ei != nil {
		if ei.Recoverable && ei.Code == "P0002" {
			return nil, models.NewTectonicError(models.ERROR_GUILD_NOT_FOUND)
		}
		return nil, s.dbError(ctx, *ei)
	}
	guild := models.GuildResponseFromDetailedRow(row)
	return &GetGuildRecordsOutput{Body: guild}, nil
}

// Teams

type AddTeammateByBossInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Boss    string `path:"boss" doc:"Boss name"`
	Body    models.InputTeammate
}

func (s *Server) AddTeammateByBoss(ctx context.Context, input *AddTeammateByBossInput) (*struct{}, error) {
	params := database.AddToTeamByBossParams{
		GuildID:  string(input.Body.GuildID),
		BossName: input.Boss,
		UserID:   string(input.Body.UserID),
	}
	ei := database.WrapExec(s.q(ctx).AddToTeamByBoss, ctx, params)
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	return nil, nil
}

type AddTeammateByRecordIdInput struct {
	GuildID  string `path:"guild_id" doc:"Guild Snowflake ID"`
	RecordID int    `path:"record_id" doc:"Record ID"`
	Body     models.InputTeammate
}

func (s *Server) AddTeammateByRecordId(ctx context.Context, input *AddTeammateByRecordIdInput) (*struct{}, error) {
	params := database.AddToTeamByIdParams{
		GuildID:  string(input.Body.GuildID),
		UserID:   string(input.Body.UserID),
		RecordID: int32(input.RecordID),
	}
	ei := database.WrapExec(s.q(ctx).AddToTeamById, ctx, params)
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	return nil, nil
}

type RemoveTeammateByBossInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Boss    string `path:"boss" doc:"Boss name"`
	Body    models.InputTeammate
}

func (s *Server) RemoveTeammateByBoss(ctx context.Context, input *RemoveTeammateByBossInput) (*struct{}, error) {
	params := database.RemoveFromTeamByBossParams{
		GuildID:  string(input.Body.GuildID),
		UserID:   string(input.Body.UserID),
		BossName: input.Boss,
	}
	rows, ei := database.WrapQuery(s.q(ctx).RemoveFromTeamByBoss, ctx, params)
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if rows == 0 {
		return nil, models.NewTectonicError(models.ERROR_TEAM_NOT_FOUND)
	}
	return nil, nil
}

type RemoveTeammateByRecordIdInput struct {
	GuildID  string `path:"guild_id" doc:"Guild Snowflake ID"`
	RecordID int    `path:"record_id" doc:"Record ID"`
	Body     models.InputTeammate
}

func (s *Server) RemoveTeammateByRecordId(ctx context.Context, input *RemoveTeammateByRecordIdInput) (*struct{}, error) {
	params := database.RemoveFromTeamByIdParams{
		GuildID:  string(input.Body.GuildID),
		UserID:   string(input.Body.UserID),
		RecordID: int32(input.RecordID),
	}
	rows, ei := database.WrapQuery(s.q(ctx).RemoveFromTeamById, ctx, params)
	if ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if rows == 0 {
		return nil, models.NewTectonicError(models.ERROR_TEAM_NOT_FOUND)
	}
	return nil, nil
}

// Records

type CreateRecordInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Body    models.InputRecord
}
type CreateRecordOutput struct {
	Body models.RecordResponse
}

// clanPBSource is the point source a new #1 gives when award_points is set.
const clanPBSource = "clan_pb"

func (s *Server) CreateRecord(ctx context.Context, input *CreateRecordInput) (*CreateRecordOutput, error) {
	res, err := s.createRecord(ctx, input.GuildID, input.Body, nil)
	if err != nil {
		return nil, err
	}
	return &CreateRecordOutput{Body: res}, nil
}

// createRecord saves a record and its team. With body.AwardPoints, a record
// that takes #1 gives each member the clan PB points: pbPoints when set (an
// approved request's amount, fixed when it was made), otherwise the guild's
// clan_pb value now.
func (s *Server) createRecord(ctx context.Context, guildID string, body models.InputRecord, pbPoints *int32) (models.RecordResponse, error) {
	res := models.RecordResponse{
		BossName:    body.BossName,
		Value:       body.Value,
		PointsGiven: []models.PointsGiven{},
	}

	bossInfo, err := s.bossInfo(ctx, body.BossName)
	if err != nil {
		return res, err
	}
	if err := checkTeamSize(bossInfo, len(body.UserIDs)); err != nil {
		return res, err
	}

	// records.date has no time zone and is read back as UTC, so store UTC.
	date := time.Now().UTC()
	if body.Date != nil {
		date = body.Date.UTC()
	}

	tx, err := s.beginTx(ctx)
	if err != nil {
		logging.From(ctx).Error("Error creating transaction", "error", err)
		return res, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}
	defer tx.Rollback(ctx)

	q := s.q(ctx).WithTx(tx)

	recordID, err := q.CreateRecord(ctx, database.CreateRecordParams{
		Value:    int32(body.Value),
		BossName: body.BossName,
		Date:     pgtype.Timestamp{Time: date, Valid: true},
		GuildID:  guildID,
	})
	if ei := database.ClassifyError(err); ei != nil {
		return res, s.dbError(ctx, *ei)
	}

	userIDs := models.SnowflakesToStrings(body.UserIDs)
	err = q.CreateTeam(ctx, database.CreateTeamParams{
		RecordID: recordID,
		UserIds:  userIDs,
		GuildID:  guildID,
	})
	if ei := database.ClassifyError(err); ei != nil {
		return res, s.dbError(ctx, *ei)
	}

	allRecords, err := q.GetBossRecords(ctx, database.GetBossRecordsParams{
		GuildID:  guildID,
		BossName: body.BossName,
	})
	if ei := database.ClassifyError(err); ei != nil {
		return res, s.dbError(ctx, *ei)
	}

	position := positionOf(rankBoss(allRecords, bossInfo.Solo, bossInfo.HigherIsBetter), recordID)
	res.RecordID = int(recordID)
	if position > 0 {
		res.Position = &position
		// The value that held this position before, for the response.
		before := rankBoss(withoutRecord(allRecords, recordID), bossInfo.Solo, bossInfo.HigherIsBetter)
		if position <= len(before) {
			res.OldValue = int(before[position-1].Value)
		}
	}

	if body.AwardPoints && position == 1 {
		var given []models.PointsGiven
		if pbPoints != nil {
			source := clanPBSource
			given, err = s.giveAwards(ctx, q, guildID, awardLink{PointSource: &source}, sameAward(userIDs, *pbPoints))
		} else {
			given, err = s.giveSourceAwards(ctx, q, guildID, clanPBSource, awardLink{}, userIDs)
		}
		if err != nil {
			return res, err
		}
		res.PointsGiven = given
	}

	if err = tx.Commit(ctx); err != nil {
		return res, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}

	return res, nil
}

// bossInfo returns the boss, or a not-found error if there is no such boss.
func (s *Server) bossInfo(ctx context.Context, boss string) (database.GetBossInfoRow, error) {
	info, err := s.q(ctx).GetBossInfo(ctx, boss)
	if ei := database.ClassifyError(err); ei != nil {
		if ei.Recoverable && ei.Code == "P0002" {
			return info, models.NewTectonicError(models.ERROR_GUILD_BOSS_NOT_FOUND)
		}
		return info, s.dbError(ctx, *ei)
	}
	return info, nil
}

type PreviewRecordInput struct {
	GuildID string   `path:"guild_id" doc:"Guild Snowflake ID"`
	Boss    string   `path:"boss" doc:"Boss name"`
	Value   int      `query:"value" required:"true" minimum:"1" doc:"The time in ticks, or the value for bosses that track something else"`
	UserIDs []string `query:"user_ids" required:"true" minItems:"1" maxItems:"8" doc:"Team member Snowflake IDs, comma-separated"`
	// RecordID previews an edit: the record is ranked as if it had this boss,
	// value and team, instead of as a new record.
	RecordID int `query:"record_id" minimum:"0" doc:"Preview an edit of this record instead of a new one"`
}
type PreviewRecordOutput struct {
	Body models.RecordPreview
}

// PreviewRecord says where a value would rank if it were saved now, without
// saving anything.
func (s *Server) PreviewRecord(ctx context.Context, input *PreviewRecordInput) (*PreviewRecordOutput, error) {
	for _, id := range input.UserIDs {
		if errs := models.DiscordSnowflake(id).Resolve(nil, huma.NewPathBuffer([]byte("user_ids"), 0)); len(errs) > 0 {
			return nil, huma.Error422UnprocessableEntity("invalid user_ids", errs...)
		}
	}

	guild, err := s.q(ctx).GetGuild(ctx, input.GuildID)
	if ei := database.ClassifyError(err); ei != nil {
		if ei.Recoverable && ei.Code == "P0002" {
			return nil, models.NewTectonicError(models.ERROR_GUILD_NOT_FOUND)
		}
		return nil, s.dbError(ctx, *ei)
	}

	bossInfo, err := s.bossInfo(ctx, input.Boss)
	if err != nil {
		return nil, err
	}
	if err := checkTeamSize(bossInfo, len(input.UserIDs)); err != nil {
		return nil, err
	}

	rows, err := s.q(ctx).GetBossRecords(ctx, database.GetBossRecordsParams{
		GuildID:  input.GuildID,
		BossName: input.Boss,
	})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	// Editing: the record's old place isn't part of the board it moves on.
	if input.RecordID > 0 {
		rows = withoutRecord(rows, int32(input.RecordID))
	}
	before := rankBoss(rows, bossInfo.Solo, bossInfo.HigherIsBetter)
	after := rankBoss(withRecord(rows, previewRecordID, int32(input.Value), input.UserIDs), bossInfo.Solo, bossInfo.HigherIsBetter)
	position := positionOf(after, previewRecordID)

	out := models.RecordPreview{
		BossName:       input.Boss,
		Value:          input.Value,
		HigherIsBetter: bossInfo.HigherIsBetter,
		Solo:           bossInfo.Solo,
		PositionCount:  int(guild.PositionCount),
		Ranking:        make([]models.RankedRecord, 0, len(after)),
	}
	for i, r := range after {
		out.Ranking = append(out.Ranking, toRankedRecord(i+1, r))
	}
	if position > 0 {
		out.Position = &position
		out.OnBoard = position <= int(guild.PositionCount)
		if position <= len(before) {
			d := toRankedRecord(position, before[position-1])
			out.Displaced = &d
		}
	}
	if bossInfo.Solo {
		for i, r := range before {
			if r.UserIDs[0] == input.UserIDs[0] {
				c := toRankedRecord(i+1, r)
				out.CurrentBest = &c
				break
			}
		}
	}
	if position == 1 {
		points, err := s.q(ctx).GetPointsValue(ctx, database.GetPointsValueParams{Event: clanPBSource, GuildID: input.GuildID})
		if ei := database.ClassifyError(err); ei != nil && !(ei.Recoverable && ei.Code == "P0002") {
			return nil, s.dbError(ctx, *ei)
		}
		out.PointsPerMember = int(points)
	}

	return &PreviewRecordOutput{Body: out}, nil
}

func toRankedRecord(position int, r rankedRecord) models.RankedRecord {
	out := models.RankedRecord{Position: position, Value: int(r.Value), UserIDs: r.UserIDs}
	if r.RecordID == previewRecordID {
		out.New = true
		return out
	}
	id := int(r.RecordID)
	out.RecordID = &id
	if !r.Date.IsZero() {
		d := r.Date
		out.Date = &d
	}
	return out
}

type GetBossRankingInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Boss    string `path:"boss" doc:"Boss name"`
}
type GetBossRankingOutput struct {
	Body struct {
		PositionCount int                   `json:"position_count" doc:"How many positions the guild's board shows"`
		Ranking       []models.RankedRecord `json:"ranking" doc:"Every ranked record for the boss, best first"`
	}
}

// GetBossRanking lists a boss's whole ranking, as the preview ranks it.
func (s *Server) GetBossRanking(ctx context.Context, input *GetBossRankingInput) (*GetBossRankingOutput, error) {
	guild, err := s.q(ctx).GetGuild(ctx, input.GuildID)
	if ei := database.ClassifyError(err); ei != nil {
		if ei.Recoverable && ei.Code == "P0002" {
			return nil, models.NewTectonicError(models.ERROR_GUILD_NOT_FOUND)
		}
		return nil, s.dbError(ctx, *ei)
	}
	bossInfo, err := s.bossInfo(ctx, input.Boss)
	if err != nil {
		return nil, err
	}
	rows, err := s.q(ctx).GetBossRecords(ctx, database.GetBossRecordsParams{GuildID: input.GuildID, BossName: input.Boss})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	out := &GetBossRankingOutput{}
	out.Body.PositionCount = int(guild.PositionCount)
	out.Body.Ranking = []models.RankedRecord{}
	for i, r := range rankBoss(rows, bossInfo.Solo, bossInfo.HigherIsBetter) {
		out.Body.Ranking = append(out.Body.Ranking, toRankedRecord(i+1, r))
	}
	return out, nil
}

type UpdateRecordInput struct {
	GuildID  string `path:"guild_id" doc:"Guild Snowflake ID"`
	RecordID int    `path:"record_id" doc:"Record ID"`
	Body     models.UpdateRecord
}
type UpdateRecordOutput struct {
	Body models.RecordResponse
}

// UpdateRecord replaces a record's boss, value, members and date, with the
// same checks as creating one. It never gives or takes back points.
func (s *Server) UpdateRecord(ctx context.Context, input *UpdateRecordInput) (*UpdateRecordOutput, error) {
	bossInfo, err := s.bossInfo(ctx, input.Body.BossName)
	if err != nil {
		return nil, err
	}
	if err := checkTeamSize(bossInfo, len(input.Body.UserIDs)); err != nil {
		return nil, err
	}

	tx, err := s.beginTx(ctx)
	if err != nil {
		logging.From(ctx).Error("Error creating transaction", "error", err)
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}
	defer tx.Rollback(ctx)
	q := s.q(ctx).WithTx(tx)

	recordID := int32(input.RecordID)
	date, err := q.GetRecordDate(ctx, database.GetRecordDateParams{GuildID: input.GuildID, RecordID: recordID})
	if ei := database.ClassifyError(err); ei != nil {
		if ei.Recoverable && ei.Code == "P0002" {
			return nil, models.NewTectonicError(models.ERROR_RECORD_NOT_FOUND)
		}
		return nil, s.dbError(ctx, *ei)
	}
	if input.Body.Date != nil {
		date = pgtype.Timestamp{Time: input.Body.Date.UTC(), Valid: true}
	}

	if _, err := q.UpdateRecord(ctx, database.UpdateRecordParams{
		Value:    int32(input.Body.Value),
		BossName: input.Body.BossName,
		Date:     date,
		GuildID:  input.GuildID,
		RecordID: recordID,
	}); err != nil {
		if ei := database.ClassifyError(err); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
	}

	// The team is replaced whole, so the team-size check sees only the new members.
	userIDs := models.SnowflakesToStrings(input.Body.UserIDs)
	if ei := database.ClassifyError(q.DeleteTeam(ctx, database.DeleteTeamParams{RecordID: recordID, GuildID: input.GuildID})); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if ei := database.ClassifyError(q.CreateTeam(ctx, database.CreateTeamParams{RecordID: recordID, UserIds: userIDs, GuildID: input.GuildID})); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	rows, err := q.GetBossRecords(ctx, database.GetBossRecordsParams{GuildID: input.GuildID, BossName: input.Body.BossName})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}

	res := models.RecordResponse{
		RecordID:    int(recordID),
		BossName:    input.Body.BossName,
		Value:       input.Body.Value,
		PointsGiven: []models.PointsGiven{},
	}
	if position := positionOf(rankBoss(rows, bossInfo.Solo, bossInfo.HigherIsBetter), recordID); position > 0 {
		res.Position = &position
	}
	return &UpdateRecordOutput{Body: res}, nil
}

type RemoveRecordInput struct {
	GuildID  string `path:"guild_id" doc:"Guild Snowflake ID"`
	RecordID int    `path:"record_id" doc:"Record ID"`
}

func (s *Server) RemoveRecord(ctx context.Context, input *RemoveRecordInput) (*struct{}, error) {
	params := database.DeleteRecordParams{
		GuildID:  input.GuildID,
		RecordID: int32(input.RecordID),
	}
	deleted, err := s.q(ctx).DeleteRecord(ctx, params)
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if deleted == 0 {
		return nil, models.NewTectonicError(models.ERROR_RECORD_NOT_FOUND)
	}
	return nil, nil
}

type ClearBossRecordsInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Boss    string `path:"boss" doc:"Boss name"`
}

func (s *Server) ClearBossRecords(ctx context.Context, input *ClearBossRecordsInput) (*struct{}, error) {
	removed, err := s.q(ctx).DeleteBossRecords(ctx, database.DeleteBossRecordsParams{
		GuildID:  input.GuildID,
		BossName: input.Boss,
	})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if removed == 0 {
		return nil, models.NewTectonicError(models.ERROR_RECORD_NOT_FOUND)
	}
	return nil, nil
}

type RevertTopRecordInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	Boss    string `path:"boss" doc:"Boss name"`
}

func (s *Server) RevertTopRecord(ctx context.Context, input *RevertTopRecordInput) (*struct{}, error) {
	removed, err := s.q(ctx).DeleteTopRecord(ctx, database.DeleteTopRecordParams{
		GuildID:  input.GuildID,
		BossName: input.Boss,
	})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if removed == 0 {
		return nil, models.NewTectonicError(models.ERROR_RECORD_NOT_FOUND)
	}
	return nil, nil
}

type RemoveUserRecordsInput struct {
	GuildID string `path:"guild_id" doc:"Guild Snowflake ID"`
	UserID  string `path:"user_id" doc:"User Snowflake ID"`
}
type RemoveUserRecordsOutput struct {
	Body struct {
		Records []database.DeleteUserRecordsRow `json:"records" doc:"The deleted records"`
	}
}

// RemoveUserRecords deletes every record the user is part of, like removing
// the user does, but keeps the user. Teammates lose those records too, since a
// record needs its full team.
func (s *Server) RemoveUserRecords(ctx context.Context, input *RemoveUserRecordsInput) (*RemoveUserRecordsOutput, error) {
	tx, err := s.beginTx(ctx)
	if err != nil {
		logging.From(ctx).Error("Error creating transaction", "error", err)
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}
	defer tx.Rollback(ctx)

	q := s.q(ctx).WithTx(tx)

	users, err := q.GetUsersById(ctx, database.GetUsersByIdParams{GuildID: input.GuildID, UserIds: []string{input.UserID}})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}
	if len(users) == 0 {
		return nil, models.NewTectonicError(models.ERROR_USER_NOT_FOUND)
	}

	records, err := q.DeleteUserRecords(ctx, database.DeleteUserRecordsParams{GuildID: input.GuildID, UserID: input.UserID})
	if ei := database.ClassifyError(err); ei != nil {
		return nil, s.dbError(ctx, *ei)
	}

	if err := tx.Commit(ctx); err != nil {
		logging.From(ctx).Error("Error committing transaction", "error", err)
		return nil, models.NewTectonicError(models.ERROR_API_UNAVAILABLE)
	}

	out := &RemoveUserRecordsOutput{}
	out.Body.Records = records
	if out.Body.Records == nil {
		out.Body.Records = []database.DeleteUserRecordsRow{}
	}
	return out, nil
}

// checkTeamSize refuses a team that isn't the size the boss takes: solo bosses
// one member, bosses named for their size (tob_4) exactly that many.
func checkTeamSize(boss database.GetBossInfoRow, members int) error {
	if boss.TeamSize > 0 && int(boss.TeamSize) != members {
		return models.NewTectonicError(models.ERROR_TEAM_SIZE_WRONG)
	}
	return nil
}
