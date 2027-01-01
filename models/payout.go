package models

import "time"

// Competition units: what a competition's gained values count, for display.
const (
	UnitXP    = "xp"    // skills
	UnitKC    = "kc"    // bosses
	UnitClues = "clues" // clue scrolls
	UnitScore = "score" // other activities (LMS, Soul Wars, league points...)
	UnitHours = "hours" // ehp and ehb
)

// Competition statuses, from its start and end against the current time.
const (
	CompetitionUpcoming = "upcoming"
	CompetitionOngoing  = "ongoing"
	CompetitionFinished = "finished"
)

// Payout row statuses: what one participating account gets, and why.
const (
	PayoutAwarded      = "awarded"       // the member gets total points
	PayoutBelowCutoff  = "below_cutoff"  // the member's best account meets no tier
	PayoutExcluded     = "excluded"      // the member was left out
	PayoutNotMember    = "not_member"    // the account isn't linked to a guild member
	PayoutNotActivated = "not_activated" // reserved: an account can only be linked to an activated member, so this isn't produced today
	PayoutAlreadyPaid  = "already_paid"  // the member was already paid for this competition
	PayoutAltAccount   = "alt_account"   // another account of the same member gained more and counts instead
)

// Competition is a Wise Old Man competition, as the points builder shows it.
type Competition struct {
	ID               int       `json:"id"`
	Title            string    `json:"title"`
	Metric           string    `json:"metric" doc:"Wise Old Man metric, e.g. slayer, vardorvis, clue_scrolls_all, ehp"`
	Type             string    `json:"type" enum:"classic,team"`
	StartsAt         time.Time `json:"starts_at"`
	EndsAt           time.Time `json:"ends_at"`
	ParticipantCount int       `json:"participant_count"`
	Status           string    `json:"status" enum:"upcoming,ongoing,finished"`
	Unit             string    `json:"unit" enum:"xp,kc,clues,score,hours" doc:"What gained counts: xp for skills, clues for clue scrolls, score for other activities, hours for ehp/ehb, kc for everything else (bosses)"`
}

// CompetitionList is one page of a guild's group competitions, newest first.
type CompetitionList struct {
	GroupID      int           `json:"group_id"`
	Total        int           `json:"total" doc:"How many competitions the group has in all"`
	Competitions []Competition `json:"competitions"`
}

// PayoutTier gives points to members who gained at least MinGained.
type PayoutTier struct {
	Points    int      `json:"points" minimum:"0" doc:"Points for reaching this tier"`
	MinGained *float64 `json:"min_gained" required:"false" nullable:"true" minimum:"0" doc:"Gained must be at least this; null means anyone who gained more than 0"`
}

// PayoutRule is how a competition's points are worked out.
type PayoutRule struct {
	Tiers          []PayoutTier       `json:"tiers" minItems:"1" maxItems:"10" doc:"A member gets the points of the best-paying tier they reach; tiers don't stack"`
	Placements     []int              `json:"placements,omitempty" required:"false" maxItems:"25" doc:"Bonus points by standing among eligible members: [1st, 2nd, ...]"`
	ExcludeUserIDs []DiscordSnowflake `json:"exclude_user_ids,omitempty" required:"false" maxItems:"500" doc:"Members to leave out"`
	Reason         string             `json:"reason,omitempty" required:"false" maxLength:"500" doc:"Why, stored on the action (overrides X-Reason)"`
}

// PayoutRow is one participating account and what its member gets.
type PayoutRow struct {
	RSN         string  `json:"rsn"`
	WomPlayerID int     `json:"wom_player_id"`
	Gained      float64 `json:"gained"`
	UserID      *string `json:"user_id" doc:"The member the account is linked to, if any"`
	Place       *int    `json:"place" doc:"Standing among eligible members (1 = top), if eligible"`
	TierIndex   *int    `json:"tier_index" doc:"Index in tiers of the tier reached, if any"`
	TierPoints  int     `json:"tier_points"`
	Bonus       int     `json:"bonus" doc:"Placement bonus"`
	Total       int     `json:"total" doc:"Points this row gives: tier_points + bonus when awarded, else 0"`
	Status      string  `json:"status" enum:"awarded,below_cutoff,excluded,not_member,not_activated,already_paid,alt_account"`
}

// PayoutTotals sums a payout.
type PayoutTotals struct {
	Points  int `json:"points" doc:"Points given in all"`
	Members int `json:"members" doc:"Members given a non-zero amount"`
}

// Payout is what a rule gives for a competition: a preview, or what was given.
type Payout struct {
	Competition Competition  `json:"competition"`
	AlreadyPaid bool         `json:"already_paid" doc:"Whether points were already given for this competition"`
	ActionID    *int64       `json:"action_id,omitempty" doc:"The action that gave the points; only on give"`
	Rows        []PayoutRow  `json:"rows" doc:"One per participating account, in competition standing"`
	Totals      PayoutTotals `json:"totals"`
}

// CustomAwardBody gives the same points to several members, with a reason.
type CustomAwardBody struct {
	UserIDs []DiscordSnowflake `json:"user_ids" minItems:"1" maxItems:"500"`
	Points  int                `json:"points" doc:"Points to give each member; negative takes them away"`
	Reason  string             `json:"reason" minLength:"1" maxLength:"500" doc:"Why, stored on the action"`
}

// CustomAward is what a custom award gave.
type CustomAward struct {
	ActionID       int64         `json:"action_id"`
	Awards         []PointsGiven `json:"awards"`
	SkippedUserIDs []string      `json:"skipped_user_ids" doc:"Listed users who aren't members of the guild, so got nothing"`
}
