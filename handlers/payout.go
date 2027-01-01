package handlers

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"tectonic-api/models"
)

// A payout works out each participating account's points from a rule, without
// touching the database, so the preview and the give can't disagree.

// payoutTier is a models.PayoutTier: reached by gaining at least MinGained,
// or anything over 0 without one.
type payoutTier struct {
	Points    int
	MinGained *float64
}

func (t payoutTier) reached(gained float64) bool {
	if t.MinGained == nil {
		return gained > 0
	}
	return gained >= *t.MinGained
}

type payoutRule struct {
	Tiers      []payoutTier
	Placements []int
	Exclude    map[string]bool
}

// payoutAccount is one competition participant, in the competition's standing.
type payoutAccount struct {
	WomID  int
	RSN    string
	Gained float64
}

// computePayout returns one row per account, in the order given, and the
// totals. members maps a WOM player ID to the guild member it's linked to;
// paid holds the members already paid for this competition.
//
// A member with several accounts counts once, with their best gain (the first
// of equal gains); their other accounts are alt_account rows. A member gets
// the points of the best-paying tier they reach. Placement bonuses go by best
// gain among eligible members: linked, not excluded and reaching a tier
// (already-paid members keep their place). Equal gains keep the order given,
// which is WOM's standing.
func computePayout(rule payoutRule, accounts []payoutAccount, members map[int]string, paid map[string]bool) ([]models.PayoutRow, models.PayoutTotals) {
	rows := make([]models.PayoutRow, len(accounts))
	best := map[string]int{} // member -> index of their best account
	for i, a := range accounts {
		rows[i] = models.PayoutRow{RSN: a.RSN, WomPlayerID: a.WomID, Gained: a.Gained}
		user, ok := members[a.WomID]
		if !ok {
			rows[i].Status = models.PayoutNotMember
			continue
		}
		rows[i].UserID = &user
		if j, seen := best[user]; !seen || a.Gained > accounts[j].Gained {
			best[user] = i
		}
	}

	var eligible []int // row index of each eligible member's best account
	for i := range rows {
		if rows[i].UserID == nil {
			continue
		}
		user := *rows[i].UserID
		switch {
		case rule.Exclude[user]:
			rows[i].Status = models.PayoutExcluded
		case best[user] != i:
			rows[i].Status = models.PayoutAltAccount
		default:
			tier := bestTier(rule.Tiers, accounts[i].Gained)
			if tier < 0 {
				rows[i].Status = models.PayoutBelowCutoff
				continue
			}
			rows[i].TierIndex = &tier
			rows[i].TierPoints = rule.Tiers[tier].Points
			eligible = append(eligible, i)
		}
	}

	slices.SortStableFunc(eligible, func(a, b int) int {
		return cmp.Compare(accounts[b].Gained, accounts[a].Gained)
	})

	var totals models.PayoutTotals
	for place, i := range eligible {
		p := place + 1
		rows[i].Place = &p
		if place < len(rule.Placements) {
			rows[i].Bonus = rule.Placements[place]
		}
		if paid[*rows[i].UserID] {
			rows[i].Status = models.PayoutAlreadyPaid
			continue
		}
		rows[i].Status = models.PayoutAwarded
		rows[i].Total = rows[i].TierPoints + rows[i].Bonus
		if rows[i].Total != 0 {
			totals.Points += rows[i].Total
			totals.Members++
		}
	}
	return rows, totals
}

// bestTier returns the index of the best-paying tier gained reaches (the first
// of equals), or -1.
func bestTier(tiers []payoutTier, gained float64) int {
	best := -1
	for i, t := range tiers {
		if t.reached(gained) && (best < 0 || t.Points > tiers[best].Points) {
			best = i
		}
	}
	return best
}

// skillMetrics are the WOM metrics whose gains are experience.
var skillMetrics = map[string]bool{
	"overall": true, "attack": true, "defence": true, "strength": true, "hitpoints": true,
	"ranged": true, "prayer": true, "magic": true, "cooking": true, "woodcutting": true,
	"fletching": true, "fishing": true, "firemaking": true, "crafting": true, "smithing": true,
	"mining": true, "herblore": true, "agility": true, "thieving": true, "slayer": true,
	"farming": true, "runecrafting": true, "hunter": true, "construction": true, "sailing": true,
}

// activityMetrics are WOM's activities other than clue scrolls: their gain is
// a score, not kills. New bosses fall through to KC.
var activityMetrics = map[string]bool{
	"league_points": true, "bounty_hunter_hunter": true, "bounty_hunter_rogue": true,
	"last_man_standing": true, "pvp_arena": true, "soul_wars_zeal": true,
	"guardians_of_the_rift": true, "colosseum_glory": true, "collections_logged": true,
}

// competitionUnit says what a metric's gains count: xp for skills, hours for
// efficient hours played or bossed, and kc for everything else, which is
// bosses (kills) and activities (clues, minigame score). A boss or activity
// WOM adds later needs no change here; a new skill does.
func competitionUnit(metric string) string {
	switch {
	case skillMetrics[metric]:
		return models.UnitXP
	case metric == "ehp" || metric == "ehb":
		return models.UnitHours
	case strings.HasPrefix(metric, "clue_scrolls_"):
		return models.UnitClues
	case activityMetrics[metric]:
		return models.UnitScore
	default:
		return models.UnitKC
	}
}

func competitionStatus(c models.WomCompetition, now time.Time) string {
	switch {
	case now.Before(c.StartsAt):
		return models.CompetitionUpcoming
	case now.Before(c.EndsAt):
		return models.CompetitionOngoing
	default:
		return models.CompetitionFinished
	}
}

func toCompetition(c models.WomCompetition, now time.Time) models.Competition {
	return models.Competition{
		ID:               c.ID,
		Title:            c.Title,
		Metric:           c.Metric,
		Type:             c.Type,
		StartsAt:         c.StartsAt,
		EndsAt:           c.EndsAt,
		ParticipantCount: c.ParticipantCount,
		Status:           competitionStatus(c, now),
		Unit:             competitionUnit(c.Metric),
	}
}
