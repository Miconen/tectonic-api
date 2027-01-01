// Package changefeed tells connected clients what changed after each committed
// write (issue #97). Notifications are best-effort: there is no backlog, and a client
// that falls behind is disconnected rather than silently missing notifications, so
// it knows to rebuild its state when it reconnects.
package changefeed

import (
	"slices"
	"sync"
)

// RecordsChanged: a boss's ranking changed (a record or its team was added,
// changed or removed). Clients redraw those bosses' boards.
type RecordsChanged struct {
	GuildID string   `json:"guild_id"`
	Bosses  []string `json:"bosses" doc:"Boss names whose records changed"`
}

// PointsChanged: members' points changed, or members were added or removed.
// Clients re-sync those members' rank roles.
type PointsChanged struct {
	GuildID string   `json:"guild_id"`
	UserIDs []string `json:"user_ids"`
}

// RequestsCreated: members submitted requests for approval. Clients showing
// the review queue add them.
type RequestsCreated struct {
	GuildID    string  `json:"guild_id"`
	RequestIDs []int64 `json:"request_ids"`
}

// RequestsResolved: requests were approved or denied, from any app. The bot
// updates their Discord messages; review queues drop them.
type RequestsResolved struct {
	GuildID    string  `json:"guild_id"`
	RequestIDs []int64 `json:"request_ids"`
}

// Types maps each notification name on the stream to its payload.
var Types = map[string]any{
	"records.changed":   RecordsChanged{},
	"points.changed":    PointsChanged{},
	"requests.created":  RequestsCreated{},
	"requests.resolved": RequestsResolved{},
}

// Notification is one kind of change in one guild, sent with the history action it came from as its ID.
type Notification struct {
	ActionID int64
	GuildID  string
	Data     any // one of the Types
}

// Change is what Derive needs from one recorded row change.
type Change struct {
	Table        string // records, teams, users or member_request
	Op           string // I, U or D
	GuildID      string
	BossName     string // records; teams via their record, if it still exists
	UserID       string // users
	PointsBefore *int   // users
	PointsAfter  *int   // users
	RequestID    int64  // member_request
	StatusBefore string // member_request
	StatusAfter  string // member_request
}

// Derive turns one action's row changes into notifications: at most one
// of each type per guild: records.changed, points.changed, requests.created,
// requests.resolved, in that order.
func Derive(actionID int64, changes []Change) []Notification {
	type acc struct {
		bosses   []string
		users    []string
		created  []int64
		resolved []int64
	}
	byGuild := map[string]*acc{}
	var guilds []string
	get := func(g string) *acc {
		a, ok := byGuild[g]
		if !ok {
			a = &acc{}
			byGuild[g] = a
			guilds = append(guilds, g)
		}
		return a
	}
	add := func(list *[]string, v string) {
		if v != "" && !slices.Contains(*list, v) {
			*list = append(*list, v)
		}
	}

	for _, c := range changes {
		if c.GuildID == "" {
			continue
		}
		switch c.Table {
		case "records", "teams":
			add(&get(c.GuildID).bosses, c.BossName)
		case "users":
			if c.Op != "U" || !equal(c.PointsBefore, c.PointsAfter) {
				add(&get(c.GuildID).users, c.UserID)
			}
		case "member_request":
			a := get(c.GuildID)
			switch {
			case c.Op == "I":
				a.created = appendNew(a.created, c.RequestID)
			case c.Op == "U" && c.StatusBefore == "pending" && c.StatusAfter != "pending":
				a.resolved = appendNew(a.resolved, c.RequestID)
			}
		}
	}

	var out []Notification
	for _, g := range guilds {
		a := byGuild[g]
		if len(a.bosses) > 0 {
			out = append(out, Notification{ActionID: actionID, GuildID: g, Data: RecordsChanged{GuildID: g, Bosses: a.bosses}})
		}
		if len(a.users) > 0 {
			out = append(out, Notification{ActionID: actionID, GuildID: g, Data: PointsChanged{GuildID: g, UserIDs: a.users}})
		}
		if len(a.created) > 0 {
			out = append(out, Notification{ActionID: actionID, GuildID: g, Data: RequestsCreated{GuildID: g, RequestIDs: a.created}})
		}
		if len(a.resolved) > 0 {
			out = append(out, Notification{ActionID: actionID, GuildID: g, Data: RequestsResolved{GuildID: g, RequestIDs: a.resolved}})
		}
	}
	return out
}

func appendNew(list []int64, v int64) []int64 {
	if v == 0 || slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

func equal(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// Buffer is how many notifications a subscriber may fall behind before it is
// disconnected.
const Buffer = 256

// Hub fans notifications out to subscribers.
type Hub struct {
	mu   sync.Mutex
	subs map[*Subscription]struct{}
}

func NewHub() *Hub { return &Hub{subs: map[*Subscription]struct{}{}} }

// Subscription receives notifications on C. C is closed when the subscription falls
// behind or is cancelled.
type Subscription struct {
	C     <-chan Notification
	c     chan Notification
	guild string
}

// Subscribe receives notifications for one guild, or every guild if guildID is "".
func (h *Hub) Subscribe(guildID string) *Subscription {
	c := make(chan Notification, Buffer)
	s := &Subscription{C: c, c: c, guild: guildID}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	return s
}

// Cancel ends a subscription. Safe to call more than once.
func (h *Hub) Cancel(s *Subscription) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.drop(s)
}

func (h *Hub) drop(s *Subscription) {
	if _, ok := h.subs[s]; ok {
		delete(h.subs, s)
		close(s.c)
	}
}

// Publish sends notifications to every matching subscriber without blocking. A
// subscriber whose buffer is full is dropped: its channel closes, so it
// reconnects and resyncs instead of missing notifications unnoticed.
func (h *Hub) Publish(ns []Notification) {
	if len(ns) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		for _, e := range ns {
			if s.guild != "" && s.guild != e.GuildID {
				continue
			}
			select {
			case s.c <- e:
			default:
				h.drop(s)
			}
			if _, ok := h.subs[s]; !ok {
				break
			}
		}
	}
}

// Subscribers is how many subscriptions are open.
func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}
