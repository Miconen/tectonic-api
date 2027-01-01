package routes_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tectonic-api/models"
)

// TestRecordPreviewAndCreate checks the preview against what create-record
// then does, a backdated insert, and that award_points gives points only for
// a new #1.
func TestRecordPreviewAndCreate(t *testing.T) {
	router := setupRouter(t)

	const (
		guild = "223456789012345678"
		alice = "887654321098765432"
		bob   = "787654321098765432"
		carol = "687654321098765432"
		boss  = "vardorvis" // solo, lower is better
	)
	base := "/api/v1/guilds/" + guild

	do := func(t *testing.T, method, path string, body any, want int, out any) {
		t.Helper()
		r := httptest.NewRequest(method, path, mustEncode(body))
		if body != nil {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatalf("decode %s: %v", w.Body.String(), err)
			}
		}
	}
	preview := func(t *testing.T, value int, user string) models.RecordPreview {
		t.Helper()
		var p models.RecordPreview
		do(t, "GET", fmt.Sprintf("%s/records/%s/preview?value=%d&user_ids=%s", base, boss, value, user), nil, http.StatusOK, &p)
		return p
	}
	create := func(t *testing.T, in models.InputRecord, want int) models.RecordResponse {
		t.Helper()
		var res models.RecordResponse
		var out any = &res
		if want != http.StatusOK {
			out = nil
		}
		do(t, "POST", base+"/records", in, want, out)
		return res
	}
	points := func(t *testing.T, user string) int {
		t.Helper()
		var u []struct {
			Points int `json:"points"`
		}
		do(t, "GET", fmt.Sprintf("%s/users/%s", base, user), nil, http.StatusOK, &u)
		if len(u) != 1 {
			t.Fatalf("user %s: got %d users", user, len(u))
		}
		return u[0].Points
	}

	do(t, "POST", "/api/v1/guilds", models.InputGuild{GuildID: guild}, http.StatusNoContent, nil)
	do(t, "POST", base+"/users", models.CreateUserBody{UserID: alice, RSN: "Comfy hug"}, http.StatusOK, nil)
	do(t, "POST", base+"/users", models.CreateUserBody{UserID: bob, RSN: "Third"}, http.StatusOK, nil)
	do(t, "POST", base+"/users", models.CreateUserBody{UserID: carol, RSN: "Carol"}, http.StatusOK, nil)
	// A guild with members can't be deleted, so remove them first.
	t.Cleanup(func() {
		for _, u := range []string{alice, bob, carol} {
			do(t, "DELETE", base+"/users/"+u, nil, http.StatusNoContent, nil)
		}
		do(t, "DELETE", base, nil, http.StatusNoContent, nil)
	})

	// Empty board: anything is #1.
	p := preview(t, 500, alice)
	if p.Position == nil || *p.Position != 1 || !p.OnBoard || p.Displaced != nil || p.PointsPerMember <= 0 {
		t.Fatalf("empty board preview: %+v", p)
	}

	// Backdated, no points asked for.
	when := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	before := points(t, alice)
	res := create(t, models.InputRecord{Value: 500, BossName: boss, UserIDs: []models.DiscordSnowflake{alice}, Date: &when}, http.StatusOK)
	if res.Position == nil || *res.Position != 1 || len(res.PointsGiven) != 0 || points(t, alice) != before {
		t.Fatalf("create without award_points: %+v", res)
	}

	// Bob ties alice: behind her. Bob beats her: takes #1 and displaces her.
	if p := preview(t, 500, bob); p.Position == nil || *p.Position != 2 {
		t.Fatalf("tie preview: %+v", p)
	}
	p = preview(t, 400, bob)
	if p.Position == nil || *p.Position != 1 || p.Displaced == nil || p.Displaced.Value != 500 || p.Displaced.Date == nil || !p.Displaced.Date.Equal(when) {
		t.Fatalf("beat preview: %+v", p)
	}
	if len(p.Ranking) != 2 || !p.Ranking[0].New || p.Ranking[0].RecordID != nil || p.Ranking[1].UserIDs[0] != alice {
		t.Fatalf("beat preview ranking: %+v", p.Ranking)
	}

	// Saving it lands where the preview said, and gives points when asked.
	before = points(t, bob)
	res = create(t, models.InputRecord{Value: 400, BossName: boss, UserIDs: []models.DiscordSnowflake{bob}, AwardPoints: true}, http.StatusOK)
	if res.Position == nil || *res.Position != 1 || res.OldValue != 500 {
		t.Fatalf("create #1: %+v", res)
	}
	if len(res.PointsGiven) != 1 || int(res.PointsGiven[0].GivenPoints) != p.PointsPerMember || points(t, bob) != before+p.PointsPerMember {
		t.Fatalf("points for #1: %+v (preview said %d)", res.PointsGiven, p.PointsPerMember)
	}

	// Alice's slower time doesn't rank over her own PB, and gives nothing.
	p = preview(t, 600, alice)
	if p.Position != nil || p.CurrentBest == nil || p.CurrentBest.Value != 500 || p.PointsPerMember != 0 {
		t.Fatalf("worse than own PB preview: %+v", p)
	}
	before = points(t, alice)
	res = create(t, models.InputRecord{Value: 450, BossName: boss, UserIDs: []models.DiscordSnowflake{alice}, AwardPoints: true}, http.StatusOK)
	if res.Position == nil || *res.Position != 2 || len(res.PointsGiven) != 0 || points(t, alice) != before {
		t.Fatalf("award_points below #1 gave points: %+v", res)
	}

	// The board agrees with the preview's ranking.
	p = preview(t, 9999, alice)
	var g models.GuildResponse
	do(t, "GET", base+"/records", nil, http.StatusOK, &g)
	var board []int
	for _, r := range g.Records {
		if r.BossName == boss {
			board = append(board, int(r.RecordID))
		}
	}
	if len(board) != 2 || p.Ranking[0].RecordID == nil || *p.Ranking[0].RecordID != board[0] || *p.Ranking[1].RecordID != board[1] {
		t.Fatalf("board %v, preview ranking %+v", board, p.Ranking)
	}

	// Invalid input.
	future := time.Now().Add(time.Hour)
	create(t, models.InputRecord{Value: 300, BossName: boss, UserIDs: []models.DiscordSnowflake{alice}, Date: &future}, http.StatusUnprocessableEntity)
	do(t, "GET", fmt.Sprintf("%s/records/%s/preview?value=100&user_ids=abc", base, boss), nil, http.StatusUnprocessableEntity, nil)
	do(t, "GET", fmt.Sprintf("%s/records/%s/preview?value=100", base, boss), nil, http.StatusUnprocessableEntity, nil)
	do(t, "GET", fmt.Sprintf("%s/records/%s/preview?value=100&user_ids=%s", base, "no_such_boss", alice), nil, http.StatusNotFound, nil)
	do(t, "GET", fmt.Sprintf("/api/v1/guilds/%s/records/%s/preview?value=100&user_ids=%s", "323456789012345678", boss, alice), nil, http.StatusNotFound, nil)

	// Team size: solo bosses take one member, bosses named for their size
	// exactly that many, ToA and Sepulchre any number.
	ids := func(us ...string) []models.DiscordSnowflake {
		out := make([]models.DiscordSnowflake, len(us))
		for i, u := range us {
			out[i] = models.DiscordSnowflake(u)
		}
		return out
	}
	create(t, models.InputRecord{Value: 300, BossName: boss, UserIDs: ids(alice, bob)}, http.StatusBadRequest)
	create(t, models.InputRecord{Value: 3000, BossName: "tob_2", UserIDs: ids(alice)}, http.StatusBadRequest)
	create(t, models.InputRecord{Value: 3000, BossName: "tob_2", UserIDs: ids(alice, bob, carol)}, http.StatusBadRequest)
	do(t, "GET", fmt.Sprintf("%s/records/tob_2/preview?value=3000&user_ids=%s", base, alice), nil, http.StatusBadRequest, nil)
	do(t, "GET", fmt.Sprintf("%s/records/tob_2/preview?value=3000&user_ids=%s,%s", base, alice, bob), nil, http.StatusOK, nil)
	create(t, models.InputRecord{Value: 3000, BossName: "tob_2", UserIDs: ids(alice, bob)}, http.StatusOK)
	// The database refuses a third member on a duo record, whatever the path.
	do(t, "POST", base+"/teams/boss/tob_2", models.InputTeammate{UserID: carol, GuildID: guild}, http.StatusBadRequest, nil)
	create(t, models.InputRecord{Value: 5000, BossName: "toa_team_300", UserIDs: ids(alice, bob, carol)}, http.StatusOK)
	create(t, models.InputRecord{Value: 5000, BossName: "toa_team_300", UserIDs: ids(carol)}, http.StatusOK)
}
