package handlers

import (
	"testing"
	"time"

	"tectonic-api/models"
)

func f(v float64) *float64 { return &v }

func TestComputePayout(t *testing.T) {
	// In competition standing. alice has two accounts; dave is excluded.
	accounts := []payoutAccount{
		{WomID: 1, RSN: "alice", Gained: 250000},
		{WomID: 2, RSN: "stranger", Gained: 220000},
		{WomID: 3, RSN: "dave", Gained: 120000},
		{WomID: 4, RSN: "bob", Gained: 60000},
		{WomID: 5, RSN: "carol", Gained: 40000},
		{WomID: 6, RSN: "alice alt", Gained: 30000},
		{WomID: 7, RSN: "erin", Gained: 0},
	}
	members := map[int]string{1: "A", 3: "D", 4: "B", 5: "C", 6: "A", 7: "E"}
	rule := payoutRule{
		Tiers:      []payoutTier{{Points: 5, MinGained: f(50000)}, {Points: 10, MinGained: f(200000)}},
		Placements: []int{15, 10, 5},
		Exclude:    map[string]bool{"D": true},
	}

	rows, totals := computePayout(rule, accounts, members, nil)
	type want struct {
		status               string
		place, tier          int // 0 = none; tier is index+1
		points, bonus, total int
	}
	wants := []want{
		{models.PayoutAwarded, 1, 2, 10, 15, 25},
		{models.PayoutNotMember, 0, 0, 0, 0, 0},
		{models.PayoutExcluded, 0, 0, 0, 0, 0},
		{models.PayoutAwarded, 2, 1, 5, 10, 15},
		{models.PayoutBelowCutoff, 0, 0, 0, 0, 0},
		{models.PayoutAltAccount, 0, 0, 0, 0, 0},
		{models.PayoutBelowCutoff, 0, 0, 0, 0, 0},
	}
	for i, w := range wants {
		r := rows[i]
		place, tier := 0, 0
		if r.Place != nil {
			place = *r.Place
		}
		if r.TierIndex != nil {
			tier = *r.TierIndex + 1
		}
		if r.Status != w.status || place != w.place || tier != w.tier || r.TierPoints != w.points || r.Bonus != w.bonus || r.Total != w.total {
			t.Errorf("row %d (%s): got %+v place %d tier %d, want %+v", i, r.RSN, r, place, tier, w)
		}
	}
	if totals.Points != 40 || totals.Members != 2 {
		t.Errorf("totals: %+v", totals)
	}

	// Already paid: no totals, but places and points still shown.
	rows, totals = computePayout(rule, accounts, members, map[string]bool{"A": true})
	if rows[0].Status != models.PayoutAlreadyPaid || rows[0].Total != 0 || rows[0].Place == nil || *rows[0].Place != 1 || rows[0].Bonus != 15 {
		t.Errorf("already paid row: %+v", rows[0])
	}
	if totals.Points != 15 || totals.Members != 1 {
		t.Errorf("totals with one paid: %+v", totals)
	}
}

func TestComputePayoutTiersAndTies(t *testing.T) {
	// null min_gained means over 0; meeting a threshold reaches it.
	accounts := []payoutAccount{{WomID: 1, Gained: 100}, {WomID: 2, Gained: 100}, {WomID: 3, Gained: 50}, {WomID: 4, Gained: 0}}
	members := map[int]string{1: "A", 2: "B", 3: "C", 4: "D"}
	rule := payoutRule{Tiers: []payoutTier{{Points: 1}, {Points: 3, MinGained: f(100)}, {Points: 2, MinGained: f(49)}}, Placements: []int{7}}
	rows, _ := computePayout(rule, accounts, members, nil)

	// 100 meets 100: the best tier reached pays 3. Equal gains keep WOM's
	// order, so A is first.
	if rows[0].TierPoints != 3 || *rows[0].TierIndex != 1 || *rows[0].Place != 1 || rows[0].Total != 10 {
		t.Errorf("A: %+v", rows[0])
	}
	if *rows[1].Place != 2 || rows[1].Total != 3 {
		t.Errorf("B: %+v", rows[1])
	}
	if rows[2].TierPoints != 2 {
		t.Errorf("C: %+v", rows[2])
	}
	if rows[3].Status != models.PayoutBelowCutoff {
		t.Errorf("D: %+v", rows[3])
	}

	// A cutoff of 0 is everyone who took part; no cutoff needs some gain.
	rows, _ = computePayout(payoutRule{Tiers: []payoutTier{{Points: 5, MinGained: f(0)}}}, accounts, members, nil)
	if rows[3].Status != models.PayoutAwarded {
		t.Errorf("zero cutoff: %+v", rows[3])
	}
}

func TestCompetitionUnitAndStatus(t *testing.T) {
	for metric, want := range map[string]string{
		"slayer": "xp", "overall": "xp", "sailing": "xp",
		"vardorvis": "kc", "clue_scrolls_all": "clues", "clue_scrolls_elite": "clues", "some_new_boss": "kc",
		"last_man_standing": "score", "soul_wars_zeal": "score",
		"ehp": "hours", "ehb": "hours",
	} {
		if got := competitionUnit(metric); got != want {
			t.Errorf("%s: got %s, want %s", metric, got, want)
		}
	}

	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	c := models.WomCompetition{StartsAt: now.Add(time.Hour), EndsAt: now.Add(2 * time.Hour)}
	if s := competitionStatus(c, now); s != models.CompetitionUpcoming {
		t.Errorf("upcoming: %s", s)
	}
	c.StartsAt = now.Add(-time.Hour)
	if s := competitionStatus(c, now); s != models.CompetitionOngoing {
		t.Errorf("ongoing: %s", s)
	}
	c.EndsAt = now
	if s := competitionStatus(c, now); s != models.CompetitionFinished {
		t.Errorf("finished: %s", s)
	}
}
