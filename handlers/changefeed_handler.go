package handlers

import (
	"context"
	"strconv"
	"time"

	"tectonic-api/logging"

	"github.com/danielgtaylor/huma/v2/sse"
)

type StreamChangesInput struct {
	GuildID string `query:"guild_id" doc:"Only this guild's notifications; all guilds if empty"`
}

// heartbeat keeps idle connections open through proxies.
const heartbeat = 25 * time.Second

// StreamChanges sends a notification after every committed write until the
// client disconnects or falls behind. There is no backlog: a client resyncs
// its state whenever it (re)connects.
func (s *Server) StreamChanges(ctx context.Context, input *StreamChangesInput, send sse.Sender) {
	sub := s.changes.Subscribe(input.GuildID)
	defer s.changes.Cancel(sub)
	log := logging.From(ctx)
	log.Info("Change feed client connected", "guild_id", input.GuildID, "subscribers", s.changes.Subscribers())

	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Info("Change feed client disconnected", "guild_id", input.GuildID)
			return
		case n, ok := <-sub.C:
			if !ok {
				log.Warn("Change feed client fell behind; disconnecting", "guild_id", input.GuildID)
				return
			}
			if err := send(sse.Message{IDString: strconv.FormatInt(n.ActionID, 10), Data: n.Data}); err != nil {
				return
			}
		case <-tick.C:
			if err := send.Comment("ping"); err != nil {
				return
			}
		}
	}
}
