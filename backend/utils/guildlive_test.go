package utils

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/TicketsBot-cloud/gdl/objects/guild"
	"github.com/TicketsBot-cloud/gdl/rest"
	"github.com/TicketsBot-cloud/gdl/rest/ratelimit"
	"github.com/TicketsBot-cloud/gdl/rest/request"
	"github.com/stretchr/testify/require"
	"github.com/ticketsbot-cloud/dashboard/backend/botcontext"
)

func TestGetGuildLive(t *testing.T) {
	public, whitelabel := &botcontext.BotContext{Token: "public"}, &botcontext.BotContext{Token: "whitelabel"}
	lookupErr := errors.New("lookup failed")
	outage, forbidden := request.RestError{StatusCode: http.StatusInternalServerError}, request.RestError{StatusCode: http.StatusForbidden}

	tests := []struct {
		name        string
		guildBot    *botcontext.BotContext // The server's own bot, the public bot when nil
		lookupErr   error
		status      map[string]int // Keyed by token
		wantErr     error
		wantFetches []string
	}{
		{name: "no whitelabel bot", status: map[string]int{"public": 200}, wantFetches: []string{"public"}},
		{name: "missing public bot is asked once", status: map[string]int{"public": 403}, wantErr: forbidden, wantFetches: []string{"public"}},
		{name: "public bot behind another context is asked once", guildBot: &botcontext.BotContext{Token: "public"}, status: map[string]int{"public": 403}, wantErr: forbidden, wantFetches: []string{"public"}},
		{name: "whitelabel-only server", guildBot: whitelabel, status: map[string]int{"whitelabel": 200, "public": 403}, wantFetches: []string{"whitelabel"}},
		{name: "stale whitelabel row", guildBot: whitelabel, status: map[string]int{"whitelabel": 403, "public": 200}, wantFetches: []string{"whitelabel", "public"}},
		{name: "revoked whitelabel token", guildBot: whitelabel, status: map[string]int{"whitelabel": 401, "public": 200}, wantFetches: []string{"whitelabel", "public"}},
		{name: "revoked whitelabel token and no public bot", guildBot: whitelabel, status: map[string]int{"whitelabel": 401, "public": 403}, wantErr: forbidden, wantFetches: []string{"whitelabel", "public"}},
		{name: "neither bot in server", guildBot: whitelabel, status: map[string]int{"whitelabel": 404, "public": 403}, wantErr: forbidden, wantFetches: []string{"whitelabel", "public"}},
		{name: "whitelabel outage falls back", guildBot: whitelabel, status: map[string]int{"whitelabel": 500, "public": 200}, wantFetches: []string{"whitelabel", "public"}},
		{name: "whitelabel outage is not blamed on the bot", guildBot: whitelabel, status: map[string]int{"whitelabel": 500, "public": 403}, wantErr: outage, wantFetches: []string{"whitelabel", "public"}},
		{name: "unusable whitelabel token falls back", lookupErr: lookupErr, status: map[string]int{"public": 200}, wantFetches: []string{"public"}},
		{name: "unusable whitelabel token is not blamed on the bot", lookupErr: lookupErr, status: map[string]int{"public": 403}, wantErr: lookupErr, wantFetches: []string{"public"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fetches []string
			getGuild = func(_ context.Context, token string, _ *ratelimit.Ratelimiter, guildId uint64) (guild.Guild, error) {
				require.Equal(t, uint64(2), guildId)
				fetches = append(fetches, token)
				if status := tt.status[token]; status != http.StatusOK {
					return guild.Guild{}, request.RestError{StatusCode: status}
				}
				return guild.Guild{Id: guildId, OwnerId: 7}, nil
			}
			guildBotContext = func(guildId uint64) (*botcontext.BotContext, error) {
				require.Equal(t, uint64(2), guildId)
				if tt.lookupErr != nil {
					return nil, tt.lookupErr
				}
				return cmp.Or(tt.guildBot, public), nil
			}
			publicBotContext = func() *botcontext.BotContext { return public }
			t.Cleanup(func() {
				getGuild, guildBotContext, publicBotContext = rest.GetGuild, botcontext.ContextForGuild, botcontext.PublicContext
			})

			g, err := GetGuildLive(context.Background(), 2)
			if tt.wantErr != nil {
				require.Equal(t, tt.wantErr, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, uint64(7), g.OwnerId)
			}
			require.True(t, slices.Equal(tt.wantFetches, fetches), "fetches %v, want %v", fetches, tt.wantFetches)
		})
	}
}
