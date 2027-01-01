package models

import (
	"time"

	"github.com/danielgtaylor/huma/v2"
)

type InputGuild struct {
	GuildID DiscordSnowflake `json:"guild_id"`
}

type InputRecord struct {
	Value    int                `json:"value"      minimum:"1"`
	BossName string             `json:"boss_name"  minLength:"1" maxLength:"50"`
	UserIDs  []DiscordSnowflake `json:"user_ids"   minItems:"1"  maxItems:"8"`
	// Date is when the PB was set, for backfilling older PBs. Defaults to now.
	Date *time.Time `json:"date,omitempty" doc:"When the PB was set (RFC 3339). Defaults to now; can't be in the future."`
	// AwardPoints gives every team member the guild's clan_pb points if the
	// record takes #1. A member's approved request sets it; a moderator
	// entering a record chooses.
	AwardPoints bool `json:"award_points,omitempty" doc:"Give each team member the guild's clan_pb points if the record takes #1."`
}

// futureDateSlack allows for clock drift between the client and the API.
const futureDateSlack = 5 * time.Minute

func (r InputRecord) Resolve(ctx huma.Context, prefix *huma.PathBuffer) []error {
	if r.Date != nil && r.Date.After(time.Now().Add(futureDateSlack)) {
		return []error{&huma.ErrorDetail{
			Location: prefix.With("date"),
			Message:  "can't be in the future",
			Value:    r.Date,
		}}
	}
	return nil
}

// UpdateRecord replaces a record's boss, value, members and date. Points it
// gave stay as they are: an edit never gives or takes back points.
type UpdateRecord struct {
	Value    int                `json:"value"      minimum:"1"`
	BossName string             `json:"boss_name"  minLength:"1" maxLength:"50"`
	UserIDs  []DiscordSnowflake `json:"user_ids"   minItems:"1"  maxItems:"8"`
	Date     *time.Time         `json:"date,omitempty" doc:"When the PB was set (RFC 3339). Omitted keeps the record's date; can't be in the future."`
}

func (r UpdateRecord) Resolve(ctx huma.Context, prefix *huma.PathBuffer) []error {
	return InputRecord{Date: r.Date}.Resolve(ctx, prefix)
}

type InputTeammate struct {
	UserID  DiscordSnowflake `json:"user_id"`
	GuildID DiscordSnowflake `json:"guild_id"`
}

type InputEvent struct {
	EventID        int      `json:"event_id"         minimum:"1"`
	TeamNames      []string `json:"team_names,omitempty"`
	PositionCutoff int      `json:"position_cutoff,omitempty" minimum:"1" maximum:"3"`
}

type InputLegacyEvent struct {
	Name    string   `json:"name"     minLength:"1" maxLength:"128"`
	UserIDs []string `json:"user_ids" minItems:"1"`
}

type CreateUserBody struct {
	UserID DiscordSnowflake `json:"user_id"`
	RSN    RSN              `json:"rsn"`
}

type CreateRsnBody struct {
	RSN RSN `json:"rsn"`
}

type CreateCombatAchievementBody struct {
	Name        string `json:"name"         minLength:"1" maxLength:"64"`
	PointSource string `json:"point_source" minLength:"1" maxLength:"32"`
}

type CompleteCombatAchievementBody struct {
	UserIDs []DiscordSnowflake `json:"user_ids" minItems:"1" maxItems:"8"`
}

type GuildCategoryMessage struct {
	MessageID DiscordSnowflake `json:"message_id"`
	Category  string           `json:"category"`
}

type PbUpdate struct {
	ChannelID        DiscordSnowflake       `json:"channel_id"`
	CategoryMessages []GuildCategoryMessage `json:"category_messages" minItems:"1"`
}

type UpdateGuildBody struct {
	ModChannelID    *DiscordSnowflake `json:"mod_channel_id,omitempty"`
	LogChannelID    *DiscordSnowflake `json:"log_channel_id,omitempty"`
	PointsChannelID *DiscordSnowflake `json:"points_channel_id,omitempty" doc:"Where the website tells members about points given from it"`
	PbUpdate        *PbUpdate         `json:"pb_update,omitempty"`
	PositionCount   *int16            `json:"position_count,omitempty"`
	WomGroupID      *int32            `json:"wom_group_id,omitempty" minimum:"0" doc:"The guild's Wise Old Man group ID; 0 clears it"`
}

type CreateGuildRankBody struct {
	Name         string  `json:"name"          minLength:"1" maxLength:"32"`
	MinPoints    int     `json:"min_points"    minimum:"0"`
	Icon         *string `json:"icon,omitempty"`
	RoleID       *string `json:"role_id,omitempty"`
	DisplayOrder int     `json:"display_order" minimum:"0"`
}

type UpdateGuildRankBody struct {
	MinPoints    *int32  `json:"min_points,omitempty"`
	Icon         *string `json:"icon,omitempty"`
	RoleID       *string `json:"role_id,omitempty"`
	DisplayOrder *int16  `json:"display_order,omitempty"`
}
