package routes_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"tectonic-api/models"
)

// TestPointsBuilder walks the website's "Give points" screen: set the guild's
// WOM group, list its competitions, preview a rule, give it once, and give
// custom points with a reason.
func TestPointsBuilder(t *testing.T) {
	h := newPointsHarness(t)
	const (
		guild = "723456789012345678"
		alice = "857654321098765432" // Comfy hug, plus Uncomfy hug
		bob   = "847654321098765432" // Third
		carol = "837654321098765432" // Carol
		dave  = "827654321098765432" // Dave
	)
	base := "/api/v1/guilds/" + guild
	h.guildWithMembers(t, guild, map[string]string{alice: "Comfy hug", bob: "Third", carol: "Carol", dave: "Dave"})
	h.do(t, "POST", base+"/users/"+alice+"/rsns", models.CreateRsnBody{RSN: "Uncomfy hug"}, http.StatusNoContent, nil)
	ctx := context.Background()

	code := func(t *testing.T, method, path string, body any, want int) uint {
		t.Helper()
		var e struct {
			Code uint `json:"code"`
		}
		h.do(t, method, path, body, want, &e)
		return e.Code
	}

	// === Group setting and competition list ===
	if c := code(t, "GET", base+"/wom/competitions", nil, http.StatusConflict); c != uint(models.ERROR_GUILD_WOM_GROUP_NOT_SET) {
		t.Fatalf("no group: code %d", c)
	}
	h.do(t, "PUT", base, models.UpdateGuildBody{WomGroupID: ptrTo(int32(777))}, http.StatusNoContent, nil)
	var g models.GuildResponse
	h.do(t, "GET", base, nil, http.StatusOK, &g)
	if g.WomGroupID == nil || *g.WomGroupID != 777 {
		t.Fatalf("wom_group_id not saved: %+v", g.WomGroupID)
	}

	var list models.CompetitionList
	h.do(t, "GET", base+"/wom/competitions", nil, http.StatusOK, &list)
	ids := func() []int {
		var out []int
		for _, c := range list.Competitions {
			out = append(out, c.ID)
		}
		return out
	}
	if fmt.Sprint(ids()) != "[90002 90001 77922]" || list.Total != 5 || list.GroupID != 777 {
		t.Fatalf("first page: %v, %+v", ids(), list)
	}
	if c := list.Competitions[0]; c.Status != models.CompetitionOngoing || c.Unit != models.UnitKC {
		t.Fatalf("ongoing boss competition: %+v", c)
	}
	if c := list.Competitions[1]; c.Status != models.CompetitionFinished || c.Unit != models.UnitXP || c.Title != "SOTW Slayer" || c.ParticipantCount != 6 {
		t.Fatalf("finished skill competition: %+v", c)
	}
	h.do(t, "GET", base+"/wom/competitions?limit=3&offset=3", nil, http.StatusOK, &list)
	if fmt.Sprint(ids()) != "[66321 11111]" {
		t.Fatalf("older page: %v", ids())
	}

	// === Preview ===
	rule := models.PayoutRule{
		Tiers:          []models.PayoutTier{{Points: 5, MinGained: ptrTo(50000.0)}, {Points: 10, MinGained: ptrTo(200000.0)}},
		Placements:     []int{15, 10, 5},
		ExcludeUserIDs: []models.DiscordSnowflake{dave},
		Reason:         "SOTW Slayer, week 51",
	}
	actions := func() int {
		var n int
		if err := h.srv.Pool().QueryRow(ctx, `SELECT count(*) FROM action WHERE guild_id = $1`, guild).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := actions()
	var p models.Payout
	h.do(t, "POST", base+"/wom/competitions/90001/payout/preview", rule, http.StatusOK, &p)
	if actions() != before {
		t.Fatal("preview recorded an action")
	}
	type row struct {
		status string
		total  int
	}
	var got []row
	for _, r := range p.Rows {
		got = append(got, row{r.Status, r.Total})
	}
	want := []row{{"awarded", 25}, {"not_member", 0}, {"excluded", 0}, {"awarded", 15}, {"below_cutoff", 0}, {"alt_account", 0}}
	if fmt.Sprint(got) != fmt.Sprint(want) || p.Totals.Points != 40 || p.Totals.Members != 2 || p.AlreadyPaid {
		t.Fatalf("preview: %v, totals %+v", got, p.Totals)
	}
	if r := p.Rows[0]; r.UserID == nil || *r.UserID != alice || r.Place == nil || *r.Place != 1 || r.TierIndex == nil || *r.TierIndex != 1 || r.Bonus != 15 || r.WomPlayerID != 39527 || r.RSN != "Comfy hug" {
		t.Fatalf("first row: %+v", r)
	}
	if r := p.Rows[1]; r.UserID != nil || r.Place != nil || r.TierIndex != nil {
		t.Fatalf("non-member row: %+v", r)
	}

	// A null min_gained is accepted.
	var raw json.RawMessage
	h.do(t, "POST", base+"/wom/competitions/90001/payout/preview", map[string]any{"tiers": []any{map[string]any{"points": 1, "min_gained": nil}}}, http.StatusOK, &raw)
	h.do(t, "POST", base+"/wom/competitions/90001/payout/preview", map[string]any{"tiers": []any{}}, http.StatusUnprocessableEntity, nil)
	h.do(t, "POST", base+"/wom/competitions/90001/payout/preview", map[string]any{"tiers": []any{map[string]any{"points": 1}}, "placements": []int{-1}}, http.StatusUnprocessableEntity, nil)

	// === Give ===
	// Not finished: previewable, not givable.
	h.do(t, "POST", base+"/wom/competitions/90002/payout/preview", rule, http.StatusOK, nil)
	if c := code(t, "POST", base+"/wom/competitions/90002/payout", rule, http.StatusConflict); c != uint(models.ERROR_WOM_COMPETITION_NOT_FINISHED) {
		t.Fatalf("unfinished give: code %d", c)
	}

	aliceBefore, bobBefore := h.points(t, guild, alice), h.points(t, guild, bob)
	var given models.Payout
	h.do(t, "POST", base+"/wom/competitions/90001/payout", rule, http.StatusOK, &given)
	if given.ActionID == nil || given.Totals != p.Totals {
		t.Fatalf("give: %+v", given)
	}
	if h.points(t, guild, alice) != aliceBefore+25 || h.points(t, guild, bob) != bobBefore+15 {
		t.Fatal("give didn't add the previewed points")
	}
	var kind, reason string
	var awards int
	if err := h.srv.Pool().QueryRow(ctx, `
		SELECT a.kind, a.reason, (SELECT count(*) FROM point_award pa WHERE pa.action_id = a.action_id AND pa.wom_competition_id = 90001)
		FROM action a WHERE a.action_id = $1`, *given.ActionID).Scan(&kind, &reason, &awards); err != nil {
		t.Fatal(err)
	}
	if kind != "give-competition-payout" || reason != rule.Reason || awards != 2 {
		t.Fatalf("action: kind %q reason %q awards %d", kind, reason, awards)
	}

	// Paid once.
	if c := code(t, "POST", base+"/wom/competitions/90001/payout", rule, http.StatusConflict); c != uint(models.ERROR_POINTS_ALREADY_GIVEN) {
		t.Fatalf("second give: code %d", c)
	}
	h.do(t, "POST", base+"/wom/competitions/90001/payout/preview", rule, http.StatusOK, &p)
	if !p.AlreadyPaid || p.Rows[0].Status != models.PayoutAlreadyPaid || p.Totals.Points != 0 {
		t.Fatalf("preview after give: %+v", p)
	}
	// The old cutoff endpoint sees the same payout.
	if c := code(t, "POST", base+"/wom/competition/90001/cutoff/1", nil, http.StatusConflict); c != uint(models.ERROR_POINTS_ALREADY_GIVEN) {
		t.Fatalf("cutoff after give: code %d", c)
	}

	// === Custom award with a reason ===
	var custom models.CustomAward
	h.do(t, "POST", base+"/points/custom", models.CustomAwardBody{
		UserIDs: []models.DiscordSnowflake{carol, dave, "111111111111111113"},
		Points:  10,
		Reason:  "Helped at the clan event",
	}, http.StatusOK, &custom)
	if len(custom.Awards) != 2 || custom.Awards[0].GivenPoints != 10 || fmt.Sprint(custom.SkippedUserIDs) != "[111111111111111113]" {
		t.Fatalf("custom award: %+v", custom)
	}
	if err := h.srv.Pool().QueryRow(ctx, `SELECT reason FROM action WHERE action_id = $1`, custom.ActionID).Scan(&reason); err != nil || reason != "Helped at the clan event" {
		t.Fatalf("custom award reason %q (%v)", reason, err)
	}
	h.do(t, "POST", base+"/points/custom", models.CustomAwardBody{UserIDs: []models.DiscordSnowflake{"111111111111111113"}, Points: 10, Reason: "x"}, http.StatusNotFound, nil)
	h.do(t, "POST", base+"/points/custom", models.CustomAwardBody{UserIDs: []models.DiscordSnowflake{carol}, Points: 0, Reason: "x"}, http.StatusUnprocessableEntity, nil)
	h.do(t, "POST", base+"/points/custom", models.CustomAwardBody{UserIDs: []models.DiscordSnowflake{carol}, Points: 5}, http.StatusUnprocessableEntity, nil)

	h.consistent(t, guild)

	// Clearing the group.
	h.do(t, "PUT", base, models.UpdateGuildBody{WomGroupID: ptrTo(int32(0))}, http.StatusNoContent, nil)
	h.do(t, "GET", base, nil, http.StatusOK, &g)
	if g.WomGroupID != nil {
		t.Fatalf("wom_group_id not cleared: %d", *g.WomGroupID)
	}
}
