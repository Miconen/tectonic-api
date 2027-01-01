package routes_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"tectonic-api/models"
)

// TestMemberRequests makes a request of every kind and approves or denies it:
// the points are the ones fixed when the request was made, approving does the
// write in the action that resolves the request, and a request resolves once.
func TestMemberRequests(t *testing.T) {
	h := newPointsHarness(t)
	const (
		guild    = "823456789012345678"
		alice    = "857654321098765432"
		bob      = "847654321098765432"
		stranger = "837654321098765432"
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
	ids := func(v ...string) []models.DiscordSnowflake {
		out := make([]models.DiscordSnowflake, len(v))
		for i, id := range v {
			out[i] = models.DiscordSnowflake(id)
		}
		return out
	}
	create := func(body models.CreateRequestBody, want int) models.MemberRequest {
		t.Helper()
		var r models.MemberRequest
		if want != http.StatusOK {
			h.do(t, "POST", base+"/requests", body, want, nil)
			return r
		}
		h.do(t, "POST", base+"/requests", body, want, &r)
		return r
	}
	reqPath := func(r models.MemberRequest, rest string) string {
		return fmt.Sprintf("%s/requests/%d%s", base, r.RequestID, rest)
	}

	// Refused up front: a non-member, a missing payload, an unknown source.
	create(models.CreateRequestBody{Kind: "split", UserIDs: ids(alice, stranger), PointSource: "split_high"}, http.StatusNotFound)
	create(models.CreateRequestBody{Kind: "pb", UserIDs: ids(alice), BossName: "vardorvis"}, http.StatusUnprocessableEntity)
	create(models.CreateRequestBody{Kind: "split", UserIDs: ids(alice), PointSource: "no_such_source"}, http.StatusNotFound)

	// Split: only the submitter gets points; it resolves once.
	split := create(models.CreateRequestBody{Kind: "split", UserIDs: ids(alice, bob), PointSource: "split_high"}, http.StatusOK)
	if split.Status != "pending" || split.Points != value["split_high"] || !split.Members[0].Awarded || split.Members[1].Awarded {
		t.Fatalf("split: %+v", split)
	}
	h.do(t, "PATCH", reqPath(split, "/message"), models.RequestMessage{
		ChannelID: ptrTo(models.DiscordSnowflake("111222333444555666")), MessageID: ptrTo(models.DiscordSnowflake("111222333444555667")),
		ScreenshotURL: ptrTo("https://cdn.discordapp.com/attachments/1/2/shot.png"),
	}, http.StatusOK, &split)
	if split.MessageID == nil || *split.MessageID != "111222333444555667" || split.ScreenshotURL == nil {
		t.Fatalf("message refs: %+v", split)
	}
	var pending []models.MemberRequest
	h.do(t, "GET", base+"/requests", nil, http.StatusOK, &pending)
	if len(pending) != 1 || pending[0].RequestID != split.RequestID {
		t.Fatalf("pending: %+v", pending)
	}

	var approved models.MemberRequest
	h.do(t, "POST", reqPath(split, "/approve"), nil, http.StatusOK, &approved)
	if approved.Status != "approved" || approved.ResolvedByID == nil || *approved.ResolvedByID != "111111111111111111" ||
		approved.Outcome == nil || len(approved.Outcome.PointsGiven) != 1 || approved.Outcome.PointsGiven[0].UserID != alice {
		t.Fatalf("split approved: %+v", approved)
	}
	if h.points(t, guild, alice) != value["split_high"] || h.points(t, guild, bob) != 0 {
		t.Fatal("split gave the wrong points")
	}
	h.do(t, "POST", reqPath(split, "/approve"), nil, http.StatusConflict, nil)
	h.do(t, "POST", reqPath(split, "/deny"), nil, http.StatusConflict, nil)
	h.do(t, "POST", base+"/requests/999999999/approve", nil, http.StatusNotFound, nil)

	// The award belongs to the action that resolved the request.
	var kind string
	err := h.srv.Pool().QueryRow(ctx, `
		SELECT a.kind FROM point_award pa JOIN action a USING (action_id)
		WHERE pa.guild_id = $1 AND pa.user_id = $2 AND pa.action_id = $3`, guild, alice, *approved.ResolvedAction).Scan(&kind)
	if err != nil || kind != "approve-request" {
		t.Fatalf("split award's action: %q (%v)", kind, err)
	}

	// PB: the points are fixed when it's made, even if clan_pb changes after.
	pb := create(models.CreateRequestBody{Kind: "pb", UserIDs: ids(bob), BossName: "vardorvis", Value: 100}, http.StatusOK)
	if pb.Points != value["clan_pb"] {
		t.Fatalf("pb points: %+v", pb)
	}
	h.do(t, "PUT", fmt.Sprintf("%s/points/clan_pb/%d", base, value["clan_pb"]+50), nil, http.StatusNoContent, nil)
	h.do(t, "POST", reqPath(pb, "/approve"), nil, http.StatusOK, &approved)
	if o := approved.Outcome; o == nil || o.Record == nil || o.Record.Position == nil || *o.Record.Position != 1 ||
		len(o.PointsGiven) != 1 || int(o.PointsGiven[0].GivenPoints) != value["clan_pb"] {
		t.Fatalf("pb approved: %+v", approved.Outcome)
	}

	// CA: every member completes it and gets points, also one who already
	// had it (helping counts).
	ca := create(models.CreateRequestBody{Kind: "ca", UserIDs: ids(alice, bob), CombatAchievement: "Ward kit"}, http.StatusOK)
	h.do(t, "POST", fmt.Sprintf("%s/combat-achievements/%s/complete", base, "Ward%20kit"),
		models.CompleteCombatAchievementBody{UserIDs: ids(bob)}, http.StatusOK, nil)
	h.do(t, "GET", reqPath(ca, ""), nil, http.StatusOK, &ca)
	if !ca.Members[0].Awarded || !ca.Members[1].Awarded {
		t.Fatalf("ca members: %+v", ca.Members)
	}
	aliceBefore, bobBefore := h.points(t, guild, alice), h.points(t, guild, bob)
	h.do(t, "POST", reqPath(ca, "/approve"), nil, http.StatusOK, &approved)
	if len(approved.Outcome.PointsGiven) != 2 || h.points(t, guild, alice) != aliceBefore+ca.Points || h.points(t, guild, bob) != bobBefore+ca.Points {
		t.Fatalf("ca approved: %+v", approved.Outcome)
	}
	// Nobody left to complete it: refused.
	create(models.CreateRequestBody{Kind: "ca", UserIDs: ids(alice, bob), CombatAchievement: "Ward kit"}, http.StatusConflict)

	// Achievement: denied with a reason, then approved; a second is refused.
	ach := create(models.CreateRequestBody{Kind: "achievement", UserIDs: ids(alice), Achievement: "Maxed"}, http.StatusOK)
	var denied models.MemberRequest
	h.do(t, "POST", reqPath(ach, "/deny"), models.DenyRequestBody{Reason: "Screenshot cropped"}, http.StatusOK, &denied)
	if denied.Status != "denied" || denied.DenyReason == nil || *denied.DenyReason != "Screenshot cropped" || denied.Members[0].Awarded {
		t.Fatalf("denied: %+v", denied)
	}
	var reason string
	if err := h.srv.Pool().QueryRow(ctx, `SELECT reason FROM action WHERE action_id = $1`, *denied.ResolvedAction).Scan(&reason); err != nil || reason != "Screenshot cropped" {
		t.Fatalf("deny action reason: %q (%v)", reason, err)
	}
	ach = create(models.CreateRequestBody{Kind: "achievement", UserIDs: ids(alice), Achievement: "Maxed"}, http.StatusOK)
	h.do(t, "POST", reqPath(ach, "/approve"), nil, http.StatusOK, nil)
	create(models.CreateRequestBody{Kind: "achievement", UserIDs: ids(alice), Achievement: "Maxed"}, http.StatusConflict)

	// Leaving cancels the member's pending requests, in the removing action:
	// their own, and PBs or CAs they're on. Someone else's split they were
	// tagged on stays.
	h.do(t, "POST", base+"/users", models.CreateUserBody{UserID: stranger, RSN: "Third"}, http.StatusOK, nil)
	own := create(models.CreateRequestBody{Kind: "split", UserIDs: ids(stranger), PointSource: "split_low"}, http.StatusOK)
	team := create(models.CreateRequestBody{Kind: "ca", UserIDs: ids(alice, stranger), CombatAchievement: "Fang kit"}, http.StatusOK)
	tagged := create(models.CreateRequestBody{Kind: "split", UserIDs: ids(alice, stranger), PointSource: "split_low"}, http.StatusOK)
	h.do(t, "DELETE", base+"/users/"+stranger, nil, http.StatusNoContent, nil)
	var removal int64
	if err := h.srv.Pool().QueryRow(ctx, `SELECT max(action_id) FROM action WHERE guild_id = $1 AND kind = 'remove-user-by-id'`, guild).Scan(&removal); err != nil {
		t.Fatal(err)
	}
	for _, r := range []models.MemberRequest{own, team} {
		h.do(t, "GET", reqPath(r, ""), nil, http.StatusOK, &r)
		if r.Status != "cancelled" || r.ResolvedAction == nil || *r.ResolvedAction != removal ||
			r.ResolvedByID == nil || *r.ResolvedByID != "111111111111111111" || r.Members[len(r.Members)-1].Points != nil {
			t.Fatalf("leaver's request: %+v", r)
		}
		h.do(t, "POST", reqPath(r, "/approve"), nil, http.StatusConflict, nil)
	}
	h.do(t, "GET", reqPath(tagged, ""), nil, http.StatusOK, &tagged)
	if tagged.Status != "pending" {
		t.Fatalf("split the leaver was tagged on: %+v", tagged)
	}
	h.do(t, "POST", reqPath(tagged, "/approve"), nil, http.StatusOK, nil)

	var all []models.MemberRequest
	h.do(t, "GET", base+"/requests?status=all", nil, http.StatusOK, &all)
	if len(all) != 8 || all[0].RequestID != tagged.RequestID {
		t.Fatalf("all requests, newest first: %d", len(all))
	}
	h.consistent(t, guild)
}
