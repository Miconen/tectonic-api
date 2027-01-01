package changefeed

import (
	"reflect"
	"testing"
)

func ptr(v int) *int { return &v }

func TestDerive(t *testing.T) {
	changes := []Change{
		{Table: "records", Op: "I", GuildID: "g1", BossName: "vardorvis"},
		{Table: "teams", Op: "I", GuildID: "g1", BossName: "vardorvis"},
		{Table: "teams", Op: "I", GuildID: "g1", BossName: "cox"},
		{Table: "users", Op: "U", GuildID: "g1", UserID: "a", PointsBefore: ptr(10), PointsAfter: ptr(20)},
		{Table: "users", Op: "U", GuildID: "g1", UserID: "b", PointsBefore: ptr(5), PointsAfter: ptr(5)}, // points unchanged
		{Table: "users", Op: "D", GuildID: "g2", UserID: "c", PointsBefore: ptr(5)},
		{Table: "teams", Op: "D", GuildID: "g2"}, // record already gone: no boss
		{Table: "records", Op: "D", GuildID: ""}, // no guild: ignored
	}
	got := Derive(7, changes)
	want := []Notification{
		{ActionID: 7, GuildID: "g1", Data: RecordsChanged{GuildID: "g1", Bosses: []string{"vardorvis", "cox"}}},
		{ActionID: 7, GuildID: "g1", Data: PointsChanged{GuildID: "g1", UserIDs: []string{"a"}}},
		{ActionID: 7, GuildID: "g2", Data: PointsChanged{GuildID: "g2", UserIDs: []string{"c"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestDeriveNothing(t *testing.T) {
	if got := Derive(1, []Change{{Table: "users", Op: "U", GuildID: "g", UserID: "a", PointsBefore: ptr(1), PointsAfter: ptr(1)}}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestHubFiltersByGuild(t *testing.T) {
	h := NewHub()
	all, one := h.Subscribe(""), h.Subscribe("g1")
	h.Publish([]Notification{{ActionID: 1, GuildID: "g1"}, {ActionID: 2, GuildID: "g2"}})

	if e := <-all.C; e.ActionID != 1 {
		t.Fatalf("all got %d", e.ActionID)
	}
	if e := <-all.C; e.ActionID != 2 {
		t.Fatalf("all got %d", e.ActionID)
	}
	if e := <-one.C; e.ActionID != 1 {
		t.Fatalf("one got %d", e.ActionID)
	}
	select {
	case e := <-one.C:
		t.Fatalf("g1 subscriber got g2 notification %+v", e)
	default:
	}
}

func TestHubDropsSlowSubscriber(t *testing.T) {
	h := NewHub()
	slow, fast := h.Subscribe(""), h.Subscribe("")
	for i := 0; i < Buffer; i++ {
		h.Publish([]Notification{{ActionID: int64(i), GuildID: "g"}})
		<-fast.C
	}
	h.Publish([]Notification{{ActionID: Buffer, GuildID: "g"}}) // one too many for slow

	n := 0
	for range slow.C { // closed after the buffered notifications
		n++
	}
	if n != Buffer {
		t.Fatalf("slow got %d buffered notifications, want %d", n, Buffer)
	}
	if e := <-fast.C; e.ActionID != Buffer {
		t.Fatalf("fast got %d", e.ActionID)
	}
	if h.Subscribers() != 1 {
		t.Fatalf("subscribers %d, want 1", h.Subscribers())
	}
	h.Cancel(slow) // already dropped: no panic
	h.Cancel(fast)
	h.Cancel(fast)
	if h.Subscribers() != 0 {
		t.Fatalf("subscribers %d, want 0", h.Subscribers())
	}
}

func TestDeriveRequests(t *testing.T) {
	changes := []Change{
		{Table: "member_request", Op: "I", GuildID: "g1", RequestID: 4, StatusAfter: "pending"},
		{Table: "member_request", Op: "U", GuildID: "g1", RequestID: 3, StatusBefore: "pending", StatusAfter: "approved"},
		{Table: "member_request", Op: "U", GuildID: "g1", RequestID: 5, StatusBefore: "pending", StatusAfter: "pending"},   // message refs set
		{Table: "member_request", Op: "U", GuildID: "g1", RequestID: 3, StatusBefore: "approved", StatusAfter: "approved"}, // outcome saved
	}
	got := Derive(9, changes)
	want := []Notification{
		{ActionID: 9, GuildID: "g1", Data: RequestsCreated{GuildID: "g1", RequestIDs: []int64{4}}},
		{ActionID: 9, GuildID: "g1", Data: RequestsResolved{GuildID: "g1", RequestIDs: []int64{3}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}
