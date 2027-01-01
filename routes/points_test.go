package routes_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"tectonic-api/actor"
	"tectonic-api/handlers"
	"tectonic-api/models"
)

// pointsHarness wraps a router and server for tests that give points and then
// check the database.
type pointsHarness struct {
	t      *testing.T
	router http.Handler
	srv    *handlers.Server
}

func newPointsHarness(t *testing.T) *pointsHarness {
	router, srv := setupServer(t)
	// main.go reads the actor headers; do the same here.
	return &pointsHarness{t: t, router: actor.Middleware(router), srv: srv}
}

func (h *pointsHarness) do(t *testing.T, method, path string, body any, want int, out any) {
	t.Helper()
	r := httptest.NewRequest(method, path, mustEncode(body))
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("X-Actor-ID", "111111111111111111")
	r.Header.Set("X-Client", "website")
	w := httptest.NewRecorder()
	h.router.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: status %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatalf("decode %s: %v", w.Body.String(), err)
		}
	}
}

func (h *pointsHarness) points(t *testing.T, guild, user string) int {
	t.Helper()
	var u []struct {
		Points int `json:"points"`
	}
	h.do(t, "GET", fmt.Sprintf("/api/v1/guilds/%s/users/%s", guild, user), nil, http.StatusOK, &u)
	if len(u) != 1 {
		t.Fatalf("user %s: got %d users", user, len(u))
	}
	return u[0].Points
}

// consistent fails unless every member's points equal the sum of their awards.
func (h *pointsHarness) consistent(t *testing.T, guild string) {
	t.Helper()
	bad, err := h.srv.Queries().GetPointAwardMismatches(context.Background(), &guild)
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) > 0 {
		t.Fatalf("points don't match their awards: %+v", bad)
	}
}

// guildWithMembers creates a guild and members (user ID -> RSN), removed again
// when the test ends.
func (h *pointsHarness) guildWithMembers(t *testing.T, guild string, members map[string]string) {
	t.Helper()
	base := "/api/v1/guilds/" + guild
	h.do(t, "POST", "/api/v1/guilds", models.InputGuild{GuildID: models.DiscordSnowflake(guild)}, http.StatusNoContent, nil)
	for id, rsn := range members {
		h.do(t, "POST", base+"/users", models.CreateUserBody{UserID: models.DiscordSnowflake(id), RSN: models.RSN(rsn)}, http.StatusOK, nil)
	}
	t.Cleanup(func() {
		for id := range members {
			h.do(t, "DELETE", base+"/users/"+id, nil, http.StatusNoContent, nil)
		}
		h.do(t, "DELETE", base, nil, http.StatusNoContent, nil)
	})
}

// TestPointAwards gives points every way the API can and checks that each
// wrote awards adding up to the member's total, that a competition pays once,
// and that users.points can't be written around the awards.
func TestPointAwards(t *testing.T) {
	h := newPointsHarness(t)
	const (
		guild = "623456789012345678"
		alice = "877654321098765432"
		bob   = "867654321098765432"
	)
	base := "/api/v1/guilds/" + guild
	h.guildWithMembers(t, guild, map[string]string{alice: "Comfy hug", bob: "Uncomfy hug"})
	ctx := context.Background()

	var sources []struct {
		Source string `json:"source"`
		Points int    `json:"points"`
	}
	h.do(t, "GET", base+"/points", nil, http.StatusOK, &sources)
	value := map[string]int{}
	for _, s := range sources {
		value[s.Source] = s.Points
	}

	// By source, for both members at once.
	var given []models.PointsGiven
	h.do(t, "PUT", fmt.Sprintf("%s/users/%s,%s/points/split_high", base, alice, bob), nil, http.StatusOK, &given)
	if len(given) != 2 || int(given[0].GivenPoints) != value["split_high"] || int(given[0].Points) != value["split_high"] {
		t.Fatalf("by source: %+v", given)
	}
	h.do(t, "PUT", fmt.Sprintf("%s/users/%s/points/no_such_source", base, alice), nil, http.StatusNotFound, nil)

	// Custom, including taking points away.
	h.do(t, "PUT", fmt.Sprintf("%s/users/%s/points/custom/-7", base, alice), nil, http.StatusOK, &given)
	if len(given) != 1 || given[0].GivenPoints != -7 || int(given[0].Points) != value["split_high"]-7 {
		t.Fatalf("custom: %+v", given)
	}
	// Nobody who is a member: nothing given.
	h.do(t, "PUT", fmt.Sprintf("%s/users/%s/points/custom/5", base, "111111111111111112"), nil, http.StatusNotFound, nil)

	// A combat achievement gives its source's points.
	h.do(t, "POST", fmt.Sprintf("%s/combat-achievements/%s/complete", base, url.PathEscape("Ward kit")),
		models.CompleteCombatAchievementBody{UserIDs: []models.DiscordSnowflake{bob}}, http.StatusOK, &given)
	if len(given) != 1 || given[0].GivenPoints <= 0 {
		t.Fatalf("combat achievement: %+v", given)
	}

	// A clan PB with award_points.
	var rec models.RecordResponse
	h.do(t, "POST", base+"/records", models.InputRecord{Value: 100, BossName: "vardorvis", UserIDs: []models.DiscordSnowflake{alice}, AwardPoints: true}, http.StatusOK, &rec)
	if len(rec.PointsGiven) != 1 || int(rec.PointsGiven[0].GivenPoints) != value["clan_pb"] {
		t.Fatalf("clan pb: %+v", rec.PointsGiven)
	}

	// The cutoff endpoint pays each member once per competition: both members
	// gained at least 30 in 66321.
	var comp handlers.CompetitionResponse
	h.do(t, "POST", base+"/wom/competition/66321/cutoff/30", nil, http.StatusOK, &comp)
	if comp.PointsGiven != value["event_participation"] || len(comp.Participants) != 2 {
		t.Fatalf("cutoff: %+v", comp)
	}
	before := h.points(t, guild, alice)
	h.do(t, "POST", base+"/wom/competition/66321/cutoff/30", nil, http.StatusConflict, nil)
	if h.points(t, guild, alice) != before {
		t.Fatal("a refused second payout changed points")
	}

	h.consistent(t, guild)

	// Every award belongs to the action of the request that gave it.
	var orphans int
	err := h.srv.Pool().QueryRow(ctx, `
		SELECT count(*) FROM point_award pa JOIN action a USING (action_id)
		WHERE pa.guild_id = $1 AND (a.guild_id IS DISTINCT FROM pa.guild_id OR a.client <> 'website')`, guild).Scan(&orphans)
	if err != nil || orphans != 0 {
		t.Fatalf("awards outside their request's action: %d (%v)", orphans, err)
	}

	// Writing users.points directly is refused.
	if _, err := h.srv.Pool().Exec(ctx, `UPDATE users SET points = points + 1 WHERE guild_id = $1`, guild); err == nil {
		t.Fatal("direct write to users.points was allowed")
	}
	// An award written outside the API still counts, under an unattributed action.
	if _, err := h.srv.Pool().Exec(ctx, `INSERT INTO point_award (guild_id, user_id, amount) VALUES ($1, $2, 3)`, guild, bob); err != nil {
		t.Fatal(err)
	}
	var kind string
	if err := h.srv.Pool().QueryRow(ctx, `
		SELECT a.kind FROM point_award pa JOIN action a USING (action_id)
		WHERE pa.guild_id = $1 ORDER BY pa.award_id DESC LIMIT 1`, guild).Scan(&kind); err != nil || kind != "unattributed" {
		t.Fatalf("award outside the API: kind %q (%v)", kind, err)
	}
	h.consistent(t, guild)

	// All guilds, not only this one.
	bad, err := h.srv.Queries().GetPointAwardMismatches(ctx, nil)
	if err != nil || len(bad) > 0 {
		t.Fatalf("mismatches in the database: %+v (%v)", bad, err)
	}
}
