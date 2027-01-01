package routes_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"tectonic-api/changefeed"
	"tectonic-api/models"
)

type sseMessage struct {
	ID, Event, Data string
}

// readMessages parses an SSE stream into messages, skipping comments.
func readMessages(body *bufio.Reader, out chan<- sseMessage) {
	defer close(out)
	var m sseMessage
	for {
		line, err := body.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\n")
		switch {
		case line == "":
			if m.Event != "" || m.Data != "" {
				out <- m
			}
			m = sseMessage{}
		case strings.HasPrefix(line, "id: "):
			m.ID = strings.TrimPrefix(line, "id: ")
		case strings.HasPrefix(line, "event: "):
			m.Event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			m.Data = strings.TrimPrefix(line, "data: ")
		}
	}
}

func TestChangeFeed(t *testing.T) {
	srv := httptest.NewServer(setupRouter(t))
	t.Cleanup(srv.Close) // registered first, so it runs after the data cleanup

	const (
		guild = "423456789012345678"
		other = "523456789012345678"
		user  = "687654321098765432"
		user2 = "587654321098765432"
		boss  = "vardorvis"
	)

	do := func(t *testing.T, method, path string, body any, want int) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, mustEncode(body))
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s %s: status %d, want %d", method, path, res.StatusCode, want)
		}
	}

	for _, g := range []string{guild, other} {
		do(t, "POST", "/api/v1/guilds", models.InputGuild{GuildID: models.DiscordSnowflake(g)}, http.StatusNoContent)
	}
	do(t, "POST", "/api/v1/guilds/"+guild+"/users", models.CreateUserBody{UserID: user, RSN: "Uncomfy hug"}, http.StatusOK)
	do(t, "POST", "/api/v1/guilds/"+other+"/users", models.CreateUserBody{UserID: user2, RSN: "Third"}, http.StatusOK)
	t.Cleanup(func() {
		do(t, "DELETE", fmt.Sprintf("/api/v1/guilds/%s/users/%s", guild, user), nil, http.StatusNoContent)
		do(t, "DELETE", fmt.Sprintf("/api/v1/guilds/%s/users/%s", other, user2), nil, http.StatusNoContent)
		for _, g := range []string{guild, other} {
			do(t, "DELETE", "/api/v1/guilds/"+g, nil, http.StatusNoContent)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/changes?guild_id="+guild, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); res.StatusCode != http.StatusOK || ct != "text/event-stream" {
		t.Fatalf("status %d, content type %q", res.StatusCode, ct)
	}
	msgs := make(chan sseMessage, 16)
	go readMessages(bufio.NewReader(res.Body), msgs)

	next := func(t *testing.T) sseMessage {
		t.Helper()
		select {
		case m, ok := <-msgs:
			if !ok {
				t.Fatal("stream closed")
			}
			return m
		case <-time.After(5 * time.Second):
			t.Fatal("no notification within 5s")
		}
		return sseMessage{}
	}

	// Another guild's write isn't sent to this subscriber.
	do(t, "POST", "/api/v1/guilds/"+other+"/records", models.InputRecord{
		Value: 450, BossName: boss, UserIDs: []models.DiscordSnowflake{user2}, AwardPoints: true,
	}, http.StatusOK)

	// A new #1 with points: one action, two notifications.
	do(t, "POST", "/api/v1/guilds/"+guild+"/records", models.InputRecord{
		Value: 500, BossName: boss, UserIDs: []models.DiscordSnowflake{user}, AwardPoints: true,
	}, http.StatusOK)

	m := next(t)
	var rc changefeed.RecordsChanged
	if m.Event != "records.changed" || json.Unmarshal([]byte(m.Data), &rc) != nil || rc.GuildID != guild || len(rc.Bosses) != 1 || rc.Bosses[0] != boss {
		t.Fatalf("first notification: %+v", m)
	}
	m2 := next(t)
	var pc changefeed.PointsChanged
	if m2.Event != "points.changed" || json.Unmarshal([]byte(m2.Data), &pc) != nil || len(pc.UserIDs) != 1 || pc.UserIDs[0] != user {
		t.Fatalf("second notification: %+v", m2)
	}
	if m.ID == "" || m.ID != m2.ID {
		t.Fatalf("both should carry the same action ID: %q, %q", m.ID, m2.ID)
	}

	// An edit that moves a record to another boss names both boards.
	req2, _ := http.NewRequest("POST", srv.URL+"/api/v1/guilds/"+guild+"/records", mustEncode(models.InputRecord{
		Value: 900, BossName: "zulrah", UserIDs: []models.DiscordSnowflake{user},
	}))
	req2.Header.Set("Content-Type", "application/json")
	res2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	var created models.RecordResponse
	if err := json.NewDecoder(res2.Body).Decode(&created); err != nil || res2.StatusCode != http.StatusOK {
		t.Fatalf("create zulrah: %d %v", res2.StatusCode, err)
	}
	res2.Body.Close()
	next(t)
	do(t, "PATCH", fmt.Sprintf("/api/v1/guilds/%s/records/id/%d", guild, created.RecordID), models.UpdateRecord{
		Value: 900, BossName: "vorkath", UserIDs: []models.DiscordSnowflake{user},
	}, http.StatusOK)
	m = next(t)
	rc = changefeed.RecordsChanged{}
	if m.Event != "records.changed" || json.Unmarshal([]byte(m.Data), &rc) != nil || !slices.Contains(rc.Bosses, "zulrah") || !slices.Contains(rc.Bosses, "vorkath") {
		t.Fatalf("moved record: %+v", m)
	}

	// A write that fails sends nothing; the next one does.
	do(t, "POST", "/api/v1/guilds/"+guild+"/records", models.InputRecord{
		Value: 400, BossName: "no_such_boss", UserIDs: []models.DiscordSnowflake{user},
	}, http.StatusNotFound)
	do(t, "DELETE", fmt.Sprintf("/api/v1/guilds/%s/users/%s/records", guild, user), nil, http.StatusOK)
	m = next(t)
	if m.Event != "records.changed" || !strings.Contains(m.Data, boss) || m.ID == m2.ID {
		t.Fatalf("after removing records: %+v", m)
	}

	// A member request: created, then resolved (approving a split also
	// changes points, sent first).
	do(t, "POST", "/api/v1/guilds/"+guild+"/requests", models.CreateRequestBody{
		Kind: "split", UserIDs: []models.DiscordSnowflake{user}, PointSource: "split_low",
	}, http.StatusOK)
	m = next(t)
	var rq changefeed.RequestsCreated
	if m.Event != "requests.created" || json.Unmarshal([]byte(m.Data), &rq) != nil || len(rq.RequestIDs) != 1 {
		t.Fatalf("request created: %+v", m)
	}
	do(t, "POST", fmt.Sprintf("/api/v1/guilds/%s/requests/%d/approve", guild, rq.RequestIDs[0]), nil, http.StatusOK)
	if m = next(t); m.Event != "points.changed" {
		t.Fatalf("approve, first: %+v", m)
	}
	var rr changefeed.RequestsResolved
	if m = next(t); m.Event != "requests.resolved" || json.Unmarshal([]byte(m.Data), &rr) != nil || !slices.Equal(rr.RequestIDs, rq.RequestIDs) {
		t.Fatalf("request resolved: %+v", m)
	}
}
