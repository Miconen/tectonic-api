package routes_test

import (
	"net/http"
	"testing"

	"tectonic-api/models"
)

// TestPointsChannel: the points channel is saved, and leaving it out of an
// update keeps it.
func TestPointsChannel(t *testing.T) {
	h := newPointsHarness(t)
	const guild = "923456789012345678"
	base := "/api/v1/guilds/" + guild
	h.guildWithMembers(t, guild, map[string]string{})

	var g models.GuildResponse
	h.do(t, "GET", base, nil, http.StatusOK, &g)
	if g.PointsChannelID != nil {
		t.Fatalf("new guild has a points channel: %v", *g.PointsChannelID)
	}

	h.do(t, "PUT", base, models.UpdateGuildBody{PointsChannelID: ptrTo(models.DiscordSnowflake("111222333444555666"))}, http.StatusNoContent, nil)
	h.do(t, "PUT", base, models.UpdateGuildBody{LogChannelID: ptrTo(models.DiscordSnowflake("111222333444555667"))}, http.StatusNoContent, nil)
	h.do(t, "GET", base, nil, http.StatusOK, &g)
	if g.PointsChannelID == nil || *g.PointsChannelID != "111222333444555666" {
		t.Fatalf("points channel: %v", g.PointsChannelID)
	}
}
