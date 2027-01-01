package models

import (
	"encoding/json"
	"time"

	"tectonic-api/database"
)

// DetailedUser - returned by user lookup and WOM competition endpoints
type DetailedUser struct {
	UserId             string                  `json:"user_id"`
	GuildId            string                  `json:"guild_id"`
	Points             int                     `json:"points"`
	Rank               int64                   `json:"rank"`
	Tier               *UserTier               `json:"tier,omitempty"`
	RSNs               []UserRsn               `json:"rsns"`
	Records            []UserRecord            `json:"records"`
	Events             []UserEvent             `json:"events"`
	Achievements       []UserAchievement       `json:"achievements"`
	CombatAchievements []UserCombatAchievement `json:"combat_achievements"`
}

// UserTier - the user's current rank tier based on points
type UserTier struct {
	Name         string  `json:"name"`
	Icon         *string `json:"icon,omitempty"`
	RoleID       *string `json:"role_id,omitempty"`
	MinPoints    int32   `json:"min_points"`
	DisplayOrder int16   `json:"display_order"`
}

// User sub-models

type UserRsn struct {
	RSN   string `json:"rsn"`
	WomId string `json:"wom_id"`
}

func UserRsnsFromRows(rows []database.GetUserRsnsRow) []UserRsn {
	result := make([]UserRsn, len(rows))
	for i := range rows {
		result[i] = UserRsn{
			RSN:   rows[i].Rsn,
			WomId: rows[i].WomID,
		}
	}
	return result
}

type UserAchievement struct {
	Name        string `json:"name"`
	Thumbnail   string `json:"thumbnail"`
	DiscordIcon string `json:"discord_icon"`
	Order       int16  `json:"order"`
}

func UserAchievementsFromRows(rows []database.GetUserAchievementsRow) []UserAchievement {
	result := make([]UserAchievement, len(rows))
	for i := range rows {
		result[i] = UserAchievement{
			Name:        rows[i].Name,
			Thumbnail:   rows[i].Thumbnail,
			DiscordIcon: rows[i].DiscordIcon,
		}
	}
	return result
}

type UserEvent struct {
	Name           string `json:"name"`
	WomID          string `json:"wom_id"`
	GuildID        string `json:"guild_id"`
	Placement      int16  `json:"placement"`
	PositionCutoff int16  `json:"position_cutoff"`
	Solo           bool   `json:"solo"`
}

func UserEventFromRows(rows []database.GetUserEventsRow) []UserEvent {
	result := make([]UserEvent, len(rows))
	for i := range rows {
		result[i] = UserEvent{
			Name:           rows[i].Name,
			WomID:          rows[i].EventID,
			GuildID:        rows[i].GuildID,
			Placement:      rows[i].Placement,
			PositionCutoff: rows[i].PositionCutoff,
			Solo:           rows[i].Solo,
		}
	}
	return result
}

type RecordTeammate struct {
	UserID  string `json:"user_id"`
	GuildID string `json:"guild_id"`
}

type UserRecord struct {
	Id          int32            `json:"record_id"`
	BossName    string           `json:"boss_name"`
	DisplayName string           `json:"display_name"`
	Category    string           `json:"category"`
	Solo        bool             `json:"solo"`
	ValueType   string           `json:"value_type"`
	Date        time.Time        `json:"date"`
	Value       int32            `json:"value"`
	Teammates   []RecordTeammate `json:"team"`
}

func UserRecordsFromRows(rows []database.GetUserRecordsRow) []UserRecord {
	if len(rows) == 0 {
		return []UserRecord{}
	}

	result := make([]UserRecord, 0)
	r := UserRecord{
		Id:        0,
		Teammates: make([]RecordTeammate, 0),
	}

	for i := range rows {
		if rows[i].RecordID != r.Id {
			if i != 0 {
				result = append(result, r)
			}
			r = UserRecord{
				Id:          rows[i].RecordID,
				BossName:    rows[i].BossName,
				DisplayName: rows[i].DisplayName,
				Category:    rows[i].Category,
				Solo:        rows[i].Solo,
				ValueType:   rows[i].ValueType,
				Date:        rows[i].Date.Time,
				Value:       rows[i].Value,
				Teammates:   make([]RecordTeammate, 0),
			}
		}
		r.Teammates = append(r.Teammates, RecordTeammate{
			UserID:  rows[i].UserID,
			GuildID: rows[i].GuildID,
		})
	}

	result = append(result, r)
	return result
}

type UserCombatAchievement struct {
	Name string `json:"name"`
}

func UserCombatAchievementsFromRows(rows []string) []UserCombatAchievement {
	result := make([]UserCombatAchievement, len(rows))
	for i := range rows {
		result[i] = UserCombatAchievement{
			Name: rows[i],
		}
	}
	return result
}

// Record creation response
type RecordResponse struct {
	BossName string `json:"boss_name"`
	Value    int    `json:"value"`
	OldValue int    `json:"value_old"`
	RecordID int    `json:"record_id"`
	Position *int   `json:"position,omitempty"`
	// PointsGiven lists each member's new total when award_points was set and
	// the record took #1; empty otherwise.
	PointsGiven []PointsGiven `json:"points_given" doc:"Points given to each team member; empty unless award_points was set and the record took #1"`
}

// RecordPreview says where a value would rank if it were saved now.
type RecordPreview struct {
	BossName       string `json:"boss_name"`
	Value          int    `json:"value"`
	HigherIsBetter bool   `json:"higher_is_better"`
	Solo           bool   `json:"solo"`
	// Position is 1-based; absent when a solo member's current best is as
	// good or better, so the new record wouldn't rank.
	Position      *int `json:"position,omitempty" doc:"Where the record would rank (1-based); absent if it wouldn't rank because the member already has a better or equal record"`
	PositionCount int  `json:"position_count" doc:"How many positions the guild's board shows"`
	OnBoard       bool `json:"on_board" doc:"Whether the position is within the board"`
	// Displaced is the record that holds Position now and would move down.
	Displaced *RankedRecord `json:"displaced,omitempty" doc:"The record now at that position, which would move down one"`
	// CurrentBest is the solo member's own ranked record, if they have one.
	CurrentBest *RankedRecord `json:"current_best,omitempty" doc:"Solo bosses: the member's current ranked record"`
	// Ranking is the boss's ranking with the value in place, marked by new.
	Ranking []RankedRecord `json:"ranking" doc:"The whole ranking as it would be, best first, with the previewed record marked as new"`
	// PointsPerMember is what award_points would give each member: the
	// guild's clan_pb points if Position is 1, otherwise 0.
	PointsPerMember int `json:"points_per_member" doc:"Points each team member would get with award_points: the guild's clan_pb points if the record would take #1, else 0"`
}

type RankedRecord struct {
	Position int        `json:"position"`
	RecordID *int       `json:"record_id,omitempty" doc:"Absent for the previewed record"`
	Value    int        `json:"value"`
	Date     *time.Time `json:"date,omitempty"`
	UserIDs  []string   `json:"user_ids"`
	New      bool       `json:"new,omitempty"`
}

// Event detail response
type DetailedEvent struct {
	Participations []EventParticipation `json:"participations"`
}

type EventParticipation struct {
	UserId    string `json:"user_id"`
	Placement int    `json:"placement"`
}

// Guild response models

type GuildTeammate struct {
	RecordID int32  `json:"record_id"`
	UserID   string `json:"user_id"`
	GuildID  string `json:"guild_id"`
}

type GuildRecord struct {
	RecordID int32  `json:"record_id"`
	Value    int32  `json:"value"`
	BossName string `json:"boss_name"`
	Date     string `json:"date"`
	GuildID  string `json:"guild_id"`
	Position int64  `json:"position"`
}

type GuildBoss struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Category    string `json:"category"`
	Solo        bool   `json:"solo"`
	ValueType   string `json:"value_type"`
	TeamSize    *int   `json:"team_size" doc:"How many members a record takes; null when any size goes"`
}

type GuildCategory struct {
	Thumbnail string `json:"thumbnail"`
	Order     int16  `json:"order"`
	Name      string `json:"name"`
}

type GuildBossEntry struct {
	Boss     string `json:"boss"`
	GuildID  string `json:"guild_id"`
	Category string `json:"category"`
}

type GuildCategoryEntry struct {
	GuildID   string `json:"guild_id"`
	Category  string `json:"category"`
	MessageID string `json:"message_id"`
}

type GuildRankResponse struct {
	Name         string  `json:"name"`
	MinPoints    int32   `json:"min_points"`
	Icon         *string `json:"icon,omitempty"`
	RoleID       *string `json:"role_id,omitempty"`
	DisplayOrder int16   `json:"display_order"`
}

type GuildDetails struct {
	Teammates       []GuildTeammate      `json:"teammates,omitempty"`
	Records         []GuildRecord        `json:"records,omitempty"`
	Bosses          []GuildBoss          `json:"bosses,omitempty"`
	Categories      []GuildCategory      `json:"categories,omitempty"`
	GuildBosses     []GuildBossEntry     `json:"guild_bosses,omitempty"`
	GuildCategories []GuildCategoryEntry `json:"guild_categories,omitempty"`
}

type GuildResponse struct {
	GuildID         string  `json:"guild_id"`
	PbChannelID     *string `json:"pb_channel_id"`
	ModChannelID    *string `json:"mod_channel_id"`
	LogChannelID    *string `json:"log_channel_id"`
	PointsChannelID *string `json:"points_channel_id" doc:"Where the website tells members about points given from it"`
	PositionCount   int16   `json:"position_count"`
	WomGroupID      *int32  `json:"wom_group_id" doc:"The guild's Wise Old Man group ID, if set"`
	UserCount       int64   `json:"user_count"`
	RecordCount     int64   `json:"record_count"`

	GuildDetails
}

func GuildResponseFromRow(row database.GetGuildRow) GuildResponse {
	return GuildResponse{
		GuildID:         row.GuildID,
		PbChannelID:     row.PbChannelID,
		ModChannelID:    row.ModChannelID,
		LogChannelID:    row.LogChannelID,
		PointsChannelID: row.PointsChannelID,
		PositionCount:   row.PositionCount,
		WomGroupID:      row.WomGroupID,
		UserCount:       row.UserCount,
		RecordCount:     row.RecordCount,
	}
}

func GuildResponseFromDetailedRow(row database.GetDetailedGuildRow) GuildResponse {
	g := GuildResponse{
		GuildID:         row.GuildID,
		PbChannelID:     row.PbChannelID,
		ModChannelID:    row.ModChannelID,
		LogChannelID:    row.LogChannelID,
		PointsChannelID: row.PointsChannelID,
		PositionCount:   row.PositionCount,
		WomGroupID:      row.WomGroupID,
		UserCount:       row.UserCount,
		RecordCount:     row.RecordCount,
		GuildDetails: GuildDetails{
			Teammates:       []GuildTeammate{},
			Records:         []GuildRecord{},
			Bosses:          []GuildBoss{},
			Categories:      []GuildCategory{},
			GuildBosses:     []GuildBossEntry{},
			GuildCategories: []GuildCategoryEntry{},
		},
	}

	json.Unmarshal(row.Teammates, &g.Teammates)
	json.Unmarshal(row.Records, &g.Records)
	json.Unmarshal(row.Bosses, &g.Bosses)
	json.Unmarshal(row.Categories, &g.Categories)
	json.Unmarshal(row.GuildBosses, &g.GuildBosses)
	json.Unmarshal(row.GuildCategories, &g.GuildCategories)

	return g
}

type LeaderboardUser struct {
	UserID  string    `json:"user_id"`
	GuildID string    `json:"guild_id"`
	Points  int32     `json:"points"`
	RSNs    []UserRsn `json:"rsns"`
}

func LeaderboardFromRows(rows []database.GetLeaderboardRow) []LeaderboardUser {
	list := make([]LeaderboardUser, 0, len(rows))
	for _, row := range rows {
		user := LeaderboardUser{
			UserID:  row.UserID,
			GuildID: row.GuildID,
			Points:  row.Points,
			RSNs:    []UserRsn{},
		}
		json.Unmarshal(row.Rsns, &user.RSNs)
		list = append(list, user)
	}
	return list
}

func GuildRanksFromRows(rows []database.GetGuildRanksRow) []GuildRankResponse {
	result := make([]GuildRankResponse, len(rows))
	for i, row := range rows {
		r := GuildRankResponse{
			Name:         row.Name,
			MinPoints:    row.MinPoints,
			DisplayOrder: row.DisplayOrder,
			Icon:         row.Icon,
			RoleID:       row.RoleID,
		}
		result[i] = r
	}
	return result
}

// PointsGiven is one member's point award and their new total.
type PointsGiven struct {
	UserID      string `json:"user_id"`
	GuildID     string `json:"guild_id"`
	Points      int32  `json:"points" doc:"The member's total after the award"`
	GivenPoints int32  `json:"given_points" doc:"The points this award gave (negative when taken)"`
}
