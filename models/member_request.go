package models

import (
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// Member requests (#114): a member's PB, split, CA or achievement submission,
// waiting for a moderator to approve or deny it.

const (
	RequestKindPB          = "pb"
	RequestKindSplit       = "split"
	RequestKindCA          = "ca"
	RequestKindAchievement = "achievement"

	RequestPending  = "pending"
	RequestApproved = "approved"
	RequestDenied   = "denied"
	// RequestCancelled: the submitter, or a member of a PB or CA team, left
	// the guild while it was pending.
	RequestCancelled = "cancelled"
)

// RequestMessage is where a request lives on Discord. The member's message
// holds the screenshot and is never deleted; the mod channel copy carries the
// buttons and is deleted once the request is resolved.
type RequestMessage struct {
	ChannelID     *DiscordSnowflake `json:"channel_id,omitempty" doc:"Channel of the member's request message"`
	MessageID     *DiscordSnowflake `json:"message_id,omitempty" doc:"The member's request message, which holds the screenshot"`
	ScreenshotURL *string           `json:"screenshot_url,omitempty" maxLength:"2000" doc:"The screenshot's attachment URL on that message. Signed Discord CDN links expire: refresh through Discord before showing it."`
	ModChannelID  *DiscordSnowflake `json:"mod_channel_id,omitempty" doc:"Channel of the moderators' copy, if there is one"`
	ModMessageID  *DiscordSnowflake `json:"mod_message_id,omitempty" doc:"The moderators' copy, with the approve and deny buttons"`
}

// CreateRequestBody is a member's submission. The points are never sent: the
// API works them out from the guild's point sources when the request is made.
type CreateRequestBody struct {
	Kind    string             `json:"kind" enum:"pb,split,ca,achievement"`
	UserIDs []DiscordSnowflake `json:"user_ids" minItems:"1" maxItems:"8" doc:"Everyone on the request, the submitter first. For a split only the submitter gets points; the others must be members. For an achievement, only the submitter."`

	BossName          string `json:"boss_name,omitempty" maxLength:"50" doc:"pb: the boss"`
	Value             int    `json:"value,omitempty" minimum:"0" doc:"pb: the time in ticks, or the value for bosses that track something else"`
	PointSource       string `json:"point_source,omitempty" maxLength:"32" doc:"split: the point source for the drop's value, such as split_high"`
	CombatAchievement string `json:"ca_name,omitempty" maxLength:"64" doc:"ca: the guild's combat achievement"`
	Achievement       string `json:"achievement_name,omitempty" maxLength:"64" doc:"achievement: the achievement"`

	RequestMessage
}

func (b CreateRequestBody) Resolve(ctx huma.Context, prefix *huma.PathBuffer) []error {
	need := func(field string, ok bool) []error {
		if ok {
			return nil
		}
		return []error{&huma.ErrorDetail{Location: prefix.With(field), Message: "required for a " + b.Kind + " request"}}
	}
	switch b.Kind {
	case RequestKindPB:
		if errs := need("boss_name", b.BossName != ""); errs != nil {
			return errs
		}
		return need("value", b.Value > 0)
	case RequestKindSplit:
		return need("point_source", b.PointSource != "")
	case RequestKindCA:
		return need("ca_name", b.CombatAchievement != "")
	case RequestKindAchievement:
		if len(b.UserIDs) != 1 {
			return []error{&huma.ErrorDetail{Location: prefix.With("user_ids"), Message: "an achievement request is for the submitter only", Value: b.UserIDs}}
		}
		return need("achievement_name", b.Achievement != "")
	}
	return nil
}

type DenyRequestBody struct {
	Reason string `json:"reason,omitempty" maxLength:"500" doc:"Why it was denied; shown to the member and kept in history"`
}

// RequestMember is a member on a request with their points now, so the
// approver sees where the request would take them.
type RequestMember struct {
	UserID  string `json:"user_id"`
	Points  *int32 `json:"points" doc:"The member's points now; null if they are no longer a member"`
	Awarded bool   `json:"awarded" doc:"Whether approving gives this member the request's points"`
}

// RequestOutcome is what approving did.
type RequestOutcome struct {
	Record      *RecordResponse `json:"record,omitempty" doc:"pb: the record created"`
	PointsGiven []PointsGiven   `json:"points_given" doc:"Each awarded member's points and new total"`
}

type MemberRequest struct {
	RequestID   int64    `json:"request_id"`
	GuildID     string   `json:"guild_id"`
	Kind        string   `json:"kind" enum:"pb,split,ca,achievement"`
	Status      string   `json:"status" enum:"pending,approved,denied,cancelled" doc:"cancelled: the submitter, or a member of a PB or CA team, left the guild while it was pending"`
	SubmitterID string   `json:"submitter_id"`
	UserIDs     []string `json:"user_ids" doc:"Everyone on the request, the submitter first"`
	Points      int      `json:"points" doc:"Points each awarded member gets on approval, fixed when the request was made. pb: only if the record takes #1."`
	PointSource *string  `json:"point_source,omitempty"`

	BossName          *string `json:"boss_name,omitempty"`
	Value             *int    `json:"value,omitempty"`
	CombatAchievement *string `json:"ca_name,omitempty"`
	Achievement       *string `json:"achievement_name,omitempty"`

	ChannelID     *string `json:"channel_id,omitempty"`
	MessageID     *string `json:"message_id,omitempty"`
	ScreenshotURL *string `json:"screenshot_url,omitempty"`
	ModChannelID  *string `json:"mod_channel_id,omitempty"`
	ModMessageID  *string `json:"mod_message_id,omitempty"`

	CreatedAt      time.Time       `json:"created_at"`
	ResolvedAt     *time.Time      `json:"resolved_at,omitempty"`
	ResolvedByID   *string         `json:"resolved_by_id,omitempty" doc:"Who approved or denied it, or removed the member whose leaving cancelled it"`
	ResolvedByName *string         `json:"resolved_by_name,omitempty"`
	ResolvedAction *int64          `json:"resolved_action_id,omitempty" doc:"The history action that resolved it"`
	DenyReason     *string         `json:"deny_reason,omitempty"`
	Outcome        *RequestOutcome `json:"outcome,omitempty" doc:"What approving did"`

	Members []RequestMember `json:"members"`
}
