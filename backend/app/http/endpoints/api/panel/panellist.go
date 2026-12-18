package api

import (
	"net/http"
	"slices"

	"github.com/TicketsBot-cloud/common/premium"
	"github.com/TicketsBot-cloud/database"
	"github.com/gin-gonic/gin"
	"github.com/ticketsbot-cloud/dashboard/backend/app"
	"github.com/ticketsbot-cloud/dashboard/backend/botcontext"
	dbclient "github.com/ticketsbot-cloud/dashboard/backend/database"
	"github.com/ticketsbot-cloud/dashboard/backend/rpc"
	"github.com/ticketsbot-cloud/dashboard/backend/utils"
	"golang.org/x/sync/errgroup"
)

func ListPanels(c *gin.Context) {
	type panelResponse struct {
		PanelId           int                        `json:"panel_id"`
		ChannelId         uint64                     `json:"channel_id,string"`
		Name              string                     `json:"name"`
		Title             string                     `json:"title"`
		Colour            *int32                     `json:"colour"`
		ButtonLabel       string                     `json:"button_label"`
		ButtonStyle       int                        `json:"button_style,string"`
		EmojiName         *string                    `json:"emoji_name,omitempty"`
		EmojiId           *uint64                    `json:"emoji_id,omitempty,string"`
		UseCustomEmoji    bool                       `json:"use_custom_emoji"`
		Emote             *string                    `json:"emote,omitempty"`
		HasSupportHours   bool                       `json:"has_support_hours"`
		IsCurrentlyActive bool                       `json:"is_currently_active"`
		Disabled          bool                       `json:"disabled"`
		ForceDisabled     bool                       `json:"force_disabled"`
		CloseReasons      database.PanelCloseReasons `json:"close_reasons"`
	}

	guildId := c.Keys["guildid"].(uint64)

	var panels []database.Panel
	var activePanelIds []int
	var closeReasons map[int]database.PanelCloseReasons

	g, ctx := errgroup.WithContext(c)

	g.Go(func() error {
		var err error
		panels, err = dbclient.Client.Panel.GetByGuildWithoutComponents(ctx, guildId)
		return err
	})

	g.Go(func() error {
		var err error
		activePanelIds, err = dbclient.Client.PanelSupportHours.GetActivePanels(ctx, guildId)
		return err
	})

	g.Go(func() error {
		var err error
		closeReasons, err = dbclient.Client.PanelCloseReasons.GetAllForGuild(ctx, guildId)
		return err
	})

	if err := g.Wait(); err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, app.NewError(err, "Failed to load panels"))
		return
	}

	allPanels, accessiblePanelIds, err := utils.GetPanelAccess(c, guildId, c.Keys["userid"].(uint64))
	if err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, app.NewError(err, "Failed to check user permissions"))
		return
	}

	activeSet := make(map[int]bool, len(activePanelIds))
	for _, id := range activePanelIds {
		activeSet[id] = true
	}

	// Check which panels have support hours configured
	supportHoursSet := make(map[int]bool)
	for _, p := range panels {
		has, err := dbclient.Client.PanelSupportHours.HasSupportHours(c, p.PanelId)
		if err != nil {
			_ = c.AbortWithError(http.StatusInternalServerError, app.NewError(err, "Failed to load panel support hours"))
			return
		}
		if has {
			supportHoursSet[p.PanelId] = true
		}
	}

	// If any panels are force-disabled and the server has premium, re-enable them all.
	hasForceDisabled := false
	for _, p := range panels {
		if p.ForceDisabled {
			hasForceDisabled = true
			break
		}
	}

	if hasForceDisabled {
		botContext, err := botcontext.ContextForGuild(guildId)
		if err != nil {
			_ = c.AbortWithError(http.StatusInternalServerError, app.NewError(err, "Failed to load panels"))
			return
		}

		premiumTier, err := rpc.PremiumClient.GetTierByGuildId(c, guildId, true, botContext.Token, botContext.RateLimiter)
		if err != nil {
			_ = c.AbortWithError(http.StatusInternalServerError, app.NewError(err, "Failed to load panels"))
			return
		}

		if premiumTier > premium.None {
			if err := dbclient.Client.Panel.EnableAll(c, guildId); err != nil {
				_ = c.AbortWithError(http.StatusInternalServerError, app.NewError(err, "Failed to load panels"))
				return
			}

			for i := range panels {
				panels[i].ForceDisabled = false
			}
		}
	}

	wrapped := make([]panelResponse, 0, len(panels))
	for _, p := range panels {
		if !allPanels && !slices.Contains(accessiblePanelIds, p.PanelId) {
			continue
		}

		hasSH := supportHoursSet[p.PanelId]

		displayName := p.Title
		if p.Name != nil && *p.Name != "" {
			displayName = *p.Name
		}

		panelCloseReasons, ok := closeReasons[p.PanelId]
		if !ok {
			panelCloseReasons = database.DefaultPanelCloseReasons()
		}

		wrapped = append(wrapped, panelResponse{
			PanelId:           p.PanelId,
			ChannelId:         p.ChannelId,
			Name:              displayName,
			Title:             p.Title,
			Colour:            p.Colour,
			ButtonLabel:       p.ButtonLabel,
			ButtonStyle:       p.ButtonStyle,
			EmojiName:         p.EmojiName,
			EmojiId:           p.EmojiId,
			UseCustomEmoji:    p.EmojiId != nil,
			Emote:             p.EmojiName,
			HasSupportHours:   hasSH,
			IsCurrentlyActive: !hasSH || activeSet[p.PanelId],
			Disabled:          p.Disabled,
			ForceDisabled:     p.ForceDisabled,
			CloseReasons:      panelCloseReasons,
		})
	}

	c.JSON(200, wrapped)
}
