package http

import (
	nethttp "net/http"
	"time"

	"github.com/TicketsBot-cloud/common/permission"
	dbmodel "github.com/TicketsBot-cloud/database"
	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-gonic/gin"
	"github.com/penglongli/gin-metrics/ginmetrics"
	"github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api"
	admin_affiliate "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/affiliate"
	admin_analytics_api "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/analytics"
	"github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/botstaff"
	admin_entitlements "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/entitlements"
	admin_featureflags "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/featureflags"
	admin_gallery "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/gallery"
	admin_globalblacklist "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/globalblacklist"
	admin_integrations "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/integrations"
	admin_polarproducts "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/polarproducts"
	admin_premiumkeys "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/premiumkeys"
	admin_serverblacklist "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/serverblacklist"
	admin_skus "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/skus"
	admin_submissionblacklist "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/submissionblacklist"
	admin_utilities "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/admin/utilities"
	api_affiliate "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/affiliate"
	api_analytics "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/analytics"
	api_audit "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/auditlog"
	api_blacklist "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/blacklist"
	api_forms "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/forms"
	api_gallery "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/gallery"
	api_gdpr "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/gdpr"
	api_integrations "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/integrations"
	api_kb "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/kb"
	api_onboarding "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/onboarding"
	api_overview "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/overview"
	api_panels "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/panel"
	api_polar "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/polar"
	api_premium "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/premium"
	api_settings "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/settings"
	api_override "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/staffoverride"
	api_tags "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/tags"
	api_team "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/team"
	api_ticket "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/ticket"
	"github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/ticket/livechat"
	api_transcripts "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/transcripts"
	api_user "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/user"
	api_whitelabel "github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/api/whitelabel"
	"github.com/ticketsbot-cloud/dashboard/backend/app/http/endpoints/root"
	"github.com/ticketsbot-cloud/dashboard/backend/app/http/middleware"
	"github.com/ticketsbot-cloud/dashboard/backend/app/http/session"
	"github.com/ticketsbot-cloud/dashboard/backend/config"
	"github.com/ticketsbot-cloud/dashboard/backend/internal/admin"
	"go.uber.org/zap"
)

func StartServer(logger *zap.Logger, sm *livechat.SocketManager) *nethttp.Server {
	logger.Info("Starting HTTP server")

	router := gin.New()
	router.Use(sentrygin.New(sentrygin.Options{}))
	router.Use(gin.Recovery())
	router.Use(middleware.Logging(logger))
	router.Use(middleware.ErrorHandler)

	// Health check - registered before rate-limit middleware so probes aren't rate-limited
	router.GET("/health", root.HealthHandler)

	router.RemoteIPHeaders = config.Conf.Server.RealIpHeaders
	if err := router.SetTrustedProxies(config.Conf.Server.TrustedProxies); err != nil {
		panic(err)
	}

	// Sessions
	session.Store = session.NewRedisStore()

	router.Use(middleware.Cors(config.Conf))

	router.Use(rl(middleware.RateLimitTypeIp, 90, time.Minute))
	router.Use(rl(middleware.RateLimitTypeIp, 40, time.Second*10))
	router.Use(rl(middleware.RateLimitTypeUser, 120, time.Minute))
	router.Use(rl(middleware.RateLimitTypeGuild, 900, time.Minute*5))

	// Metrics
	if len(config.Conf.Server.MetricHost) > 0 {
		monitor := ginmetrics.GetMonitor()
		monitor.UseWithoutExposingEndpoint(router)
		monitor.SetMetricPath("/metrics")

		metricRouter := gin.New()
		metricRouter.Use(gin.Recovery())
		metricRouter.Use(middleware.Logging(logger))

		monitor.Expose(metricRouter)

		go func() {
			if err := metricRouter.Run(config.Conf.Server.MetricHost); err != nil {
				panic(err)
			}
		}()
	}

	// util endpoints
	router.GET("/ip", root.IpHandler)
	router.GET("/robots.txt", func(ctx *gin.Context) {
		ctx.String(200, "Disallow: /")
	})

	router.POST("/callback", middleware.VerifyXTicketsHeader, root.CallbackHandler)
	router.POST("/logout", middleware.VerifyXTicketsHeader, middleware.AuthenticateToken, root.LogoutHandler)

	router.GET("/unsubscribe", root.UnsubscribeHandler)
	router.POST("/unsubscribe", root.UnsubscribeHandler)

	// Public KB routes - no authentication required
	kbPublic := router.Group("/api/kb/public/:guildId",
		rl(middleware.RateLimitTypeIp, 30, time.Minute),
		rl(middleware.RateLimitTypeIp, 10, time.Second*10),
	)
	{
		kbPublic.GET("/info", api_kb.PublicGuildInfoHandler)
		kbPublic.GET("/articles", api_kb.PublicListArticlesHandler)
		kbPublic.GET("/articles/:slug", api_kb.PublicGetArticleBySlugHandler)
		kbPublic.GET("/categories", api_kb.PublicListCategoriesHandler)
		kbPublic.GET("/search", api_kb.PublicSearchHandler)
		kbPublic.POST("/articles/:slug/feedback",
			rl(middleware.RateLimitTypeIp, 10, time.Minute),
			rl(middleware.RateLimitTypeIp, 3, time.Second*10),
			api_kb.PublicArticleFeedbackHandler,
		)
	}

	apiGroup := router.Group("/api", middleware.VerifyXTicketsHeader, middleware.AuthenticateToken, middleware.SentryUser, middleware.UpdateLastSeen)
	{
		{
			integrationGroup := apiGroup.Group("/integrations")

			integrationGroup.GET("/self", api_integrations.GetOwnedIntegrationsHandler)
			integrationGroup.GET("/view/:integrationid", api_integrations.GetIntegrationHandler)
			integrationGroup.GET("/view/:integrationid/detail", api_integrations.GetIntegrationDetailedHandler)
			integrationGroup.POST("/:integrationid/public", api_integrations.SetIntegrationPublicHandler)
			integrationGroup.PATCH("/:integrationid", api_integrations.UpdateIntegrationHandler)
			integrationGroup.DELETE("/:integrationid", api_integrations.DeleteIntegrationHandler)
			apiGroup.POST("/integrations", api_integrations.CreateIntegrationHandler)
		}

		// Public gallery routes (authenticated but no guild context)
		apiGroup.GET("/gallery", api_gallery.BrowseHandler)
		apiGroup.GET("/gallery/:id", api_gallery.GetHandler)

		apiGroup.GET("/premium/products", api_polar.GetProducts)

		{
			premiumGroup := apiGroup.Group("/premium/@me")
			premiumGroup.GET("/entitlements", api_premium.GetEntitlements)
			premiumGroup.PUT("/active-guilds", api_premium.SetActiveGuilds)

			{
				polarGroup := premiumGroup.Group("/polar")
				polarGroup.POST("/checkout",
					rl(middleware.RateLimitTypeUser, 5, time.Minute),
					api_polar.CreateCheckout,
				)
				polarGroup.GET("/subscriptions", api_polar.GetSubscriptions)
				polarGroup.POST("/subscriptions/:subid/cancel",
					rl(middleware.RateLimitTypeUser, 3, time.Minute),
					api_polar.CancelSubscription,
				)
				polarGroup.POST("/subscriptions/:subid/uncancel",
					rl(middleware.RateLimitTypeUser, 3, time.Minute),
					api_polar.UncancelSubscription,
				)
				polarGroup.POST("/subscriptions/:subid/change",
					rl(middleware.RateLimitTypeUser, 3, time.Minute),
					api_polar.ChangeSubscription,
				)
				polarGroup.GET("/orders", api_polar.GetOrders)
				polarGroup.GET("/orders/:orderid/invoice",
					rl(middleware.RateLimitTypeUser, 10, time.Minute),
					api_polar.GetOrderInvoice,
				)
			}
		}

		{
			affiliateGroup := apiGroup.Group("/affiliate/@me")
			affiliateGroup.GET("", api_affiliate.GetStatus)
			affiliateGroup.POST("/apply", rl(middleware.RateLimitTypeUser, 3, time.Minute), api_affiliate.Apply)
			affiliateGroup.GET("/referrals", api_affiliate.ListReferrals)
			affiliateGroup.POST("/redeem", rl(middleware.RateLimitTypeUser, 3, time.Minute), api_affiliate.Redeem)
			affiliateGroup.POST("/verify-email", rl(middleware.RateLimitTypeUser, 5, time.Minute), api_affiliate.VerifyEmail)
			affiliateGroup.POST("/resend-verification", rl(middleware.RateLimitTypeUser, 3, 5*time.Minute), api_affiliate.ResendVerification)
		}
	}

	guildAuthApiAdmin := apiGroup.Group("/:id", middleware.AuthenticateGuild(permission.Admin), middleware.SentryUser)
	guildAuthApiSupport := apiGroup.Group("/:id", middleware.AuthenticateGuild(permission.Support), middleware.SentryUser)
	guildApiNoAuth := apiGroup.Group("/:id", middleware.ParseGuildId, middleware.SentryUser)
	{
		guildAuthApiSupport.GET("/guild", api.GuildHandler)
		guildAuthApiSupport.GET("/channels", api.ChannelsHandler)
		guildAuthApiSupport.GET("/premium", api.PremiumHandler)
		guildAuthApiSupport.GET("/user/:user", api.UserHandler)
		guildAuthApiSupport.GET("/roles", api.RolesHandler)
		guildAuthApiSupport.GET("/feature-flags", api_user.GetGuildFeatureFlags)
		guildAuthApiSupport.GET("/emojis", rl(middleware.RateLimitTypeGuild, 10, time.Second*30), api.EmojisHandler)
		guildAuthApiSupport.GET("/members/search",
			rl(middleware.RateLimitTypeGuild, 5, time.Second),
			rl(middleware.RateLimitTypeGuild, 10, time.Second*30),
			rl(middleware.RateLimitTypeGuild, 75, time.Minute*30),
			api.SearchMembers,
		)

		// Must be readable to load transcripts page
		guildAuthApiSupport.GET("/settings", api_settings.GetSettingsHandler)
		guildAuthApiAdmin.POST("/settings", api_settings.UpdateSettingsHandler)

		guildAuthApiSupport.GET("/blacklist", api_blacklist.GetBlacklistHandler)
		guildAuthApiSupport.POST("/blacklist", api_blacklist.AddBlacklistHandler)
		guildAuthApiSupport.DELETE("/blacklist/user/:user", api_blacklist.RemoveUserBlacklistHandler)
		guildAuthApiSupport.DELETE("/blacklist/role/:role", api_blacklist.RemoveRoleBlacklistHandler)

		// Must be readable to load transcripts page
		guildAuthApiSupport.GET("/panels", api_panels.ListPanels)
		guildAuthApiAdmin.GET("/panels/:panelid", api_panels.GetPanel)
		guildAuthApiAdmin.GET("/panels/perm-check", api_panels.PermCheckHandler)
		guildAuthApiAdmin.POST("/panels", api_panels.CreatePanel)
		guildAuthApiAdmin.POST("/panels/:panelid", rl(middleware.RateLimitTypeGuild, 5, 5*time.Second), api_panels.ResendPanel)
		guildAuthApiAdmin.PATCH("/panels/:panelid", api_panels.UpdatePanel)
		guildAuthApiAdmin.DELETE("/panels/:panelid", api_panels.DeletePanel)

		guildAuthApiAdmin.DELETE("/panels/:panelid/cooldowns", api_panels.ResetPanelCooldowns)

		// Support hours endpoints
		guildAuthApiAdmin.GET("/panels/:panelid/support-hours", api_panels.GetSupportHours)
		guildAuthApiAdmin.POST("/panels/:panelid/support-hours", api_panels.SetSupportHours)
		guildAuthApiAdmin.DELETE("/panels/:panelid/support-hours", api_panels.DeleteSupportHours)
		guildAuthApiSupport.GET("/panels/:panelid/is-active", api_panels.IsPanelActive)

		guildAuthApiAdmin.GET("/multi-panels", api_panels.MultiPanelList)
		guildAuthApiAdmin.GET("/multi-panels/:panelid", api_panels.MultiPanelGet)
		guildAuthApiAdmin.POST("/multi-panels", api_panels.MultiPanelCreate)
		guildAuthApiAdmin.POST("/multi-panels/:panelid", rl(middleware.RateLimitTypeGuild, 5, 5*time.Second), api_panels.MultiPanelResend)
		guildAuthApiAdmin.PATCH("/multi-panels/:panelid", api_panels.MultiPanelUpdate)
		guildAuthApiAdmin.DELETE("/multi-panels/:panelid", api_panels.MultiPanelDelete)

		guildAuthApiAdmin.GET("/forms", api_forms.GetForms)
		guildAuthApiAdmin.POST("/forms", rl(middleware.RateLimitTypeGuild, 30, time.Hour), api_forms.CreateForm)
		guildAuthApiAdmin.PATCH("/forms/:form-id", rl(middleware.RateLimitTypeGuild, 30, time.Hour), api_forms.UpdateForm)
		guildAuthApiAdmin.DELETE("/forms/:form-id", api_forms.DeleteForm)
		guildAuthApiAdmin.PATCH("/forms/:form-id/inputs", api_forms.UpdateInputs)

		// Should be a GET, but easier to take a body for development purposes
		guildAuthApiSupport.POST("/transcripts",
			rl(middleware.RateLimitTypeUser, 5, 5*time.Second),
			rl(middleware.RateLimitTypeUser, 20, time.Minute),
			api_transcripts.ListTranscripts,
		)
		guildAuthApiSupport.DELETE("/transcripts/:ticketId", rl(middleware.RateLimitTypeGuild, 20, time.Minute), api_transcripts.DeleteTranscript)
		guildAuthApiSupport.GET("/transcripts/:ticketId/export", rl(middleware.RateLimitTypeGuild, 20, time.Minute), api_transcripts.ExportTranscript)

		// Allow regular users to get their own transcripts, make sure you check perms inside
		guildApiNoAuth.GET("/transcripts/:ticketId", rl(middleware.RateLimitTypeGuild, 10, 10*time.Second), api_transcripts.GetTranscriptHandler)
		guildApiNoAuth.GET("/transcripts/:ticketId/render", rl(middleware.RateLimitTypeGuild, 10, 10*time.Second), api_transcripts.GetTranscriptRenderHandler)

		// Ticket label CRUD (admin-only for mutations, support-level for reads)
		guildAuthApiSupport.GET("/ticket-labels", api_ticket.ListTicketLabels)
		guildAuthApiAdmin.POST("/ticket-labels", rl(middleware.RateLimitTypeGuild, 10, time.Minute), api_ticket.CreateTicketLabel)
		guildAuthApiAdmin.PATCH("/ticket-labels/:labelid", api_ticket.UpdateTicketLabel)
		guildAuthApiAdmin.DELETE("/ticket-labels/:labelid", api_ticket.DeleteTicketLabel)

		// Ticket label assignments - support level
		guildAuthApiSupport.GET("/tickets/:ticketId/labels", api_ticket.GetTicketLabels)
		guildAuthApiSupport.PUT("/tickets/:ticketId/labels", api_ticket.SetTicketLabels)
		guildAuthApiSupport.DELETE("/tickets/:ticketId/labels/:labelid", api_ticket.RemoveTicketLabel)

		guildAuthApiSupport.GET("/tickets", api_ticket.GetTickets)
		guildAuthApiSupport.POST("/tickets", api_ticket.GetTickets)
		guildAuthApiSupport.GET("/tickets/:ticketId", api_ticket.GetTicket)
		guildAuthApiSupport.POST("/tickets/:ticketId", rl(middleware.RateLimitTypeGuild, 5, time.Second*5), api_ticket.SendMessage)
		guildAuthApiSupport.POST("/tickets/:ticketId/tag", rl(middleware.RateLimitTypeGuild, 5, time.Second*5), api_ticket.SendTag)
		guildAuthApiSupport.GET("/tickets/:ticketId/members", api_ticket.GetTicketMembers)
		guildAuthApiSupport.DELETE("/tickets/:ticketId", api_ticket.CloseTicket)
		guildAuthApiSupport.POST("/tickets/:ticketId/claim", api_ticket.ClaimTicket)
		guildAuthApiSupport.DELETE("/tickets/:ticketId/claim", api_ticket.UnclaimTicket)
		guildAuthApiSupport.POST("/tickets/:ticketId/transfer", api_ticket.TransferTicket)
		guildAuthApiSupport.POST("/tickets/:ticketId/close-request", api_ticket.CloseRequest)
		guildAuthApiSupport.POST("/tickets/bulk-close", rl(middleware.RateLimitTypeGuild, 5, time.Minute), api_ticket.BulkCloseTickets)
		guildAuthApiSupport.POST("/tickets/bulk-close-request", rl(middleware.RateLimitTypeGuild, 5, time.Minute), api_ticket.BulkCloseRequest)
		guildAuthApiSupport.POST("/tickets/bulk-send-message", rl(middleware.RateLimitTypeGuild, 5, time.Minute), api_ticket.BulkSendMessage)
		guildAuthApiSupport.POST("/tickets/bulk-send-tag", rl(middleware.RateLimitTypeGuild, 5, time.Minute), api_ticket.BulkSendTag)
		guildAuthApiSupport.PATCH("/tickets/:ticketId/close-reason", api_ticket.UpdateCloseReason)

		// Websockets do not support headers: so we must implement authentication over the WS connection
		router.GET("/api/:id/tickets/:ticketId/live-chat", livechat.GetLiveChatHandler(sm))

		guildAuthApiSupport.GET("/tags", api_tags.TagsListHandler)
		guildAuthApiSupport.PUT("/tags", api_tags.CreateTag)
		guildAuthApiSupport.DELETE("/tags", api_tags.DeleteTag)
		guildAuthApiSupport.POST("/tags/aliases/resync", rl(middleware.RateLimitTypeGuild, 10, time.Minute), api_tags.ResyncTagAliases)
		guildAuthApiSupport.GET("/tags/aliases/resync/status", api_tags.TagAliasResyncStatusHandler)

		guildAuthApiAdmin.GET("/team", api_team.GetTeams)
		guildAuthApiAdmin.GET("/team/:teamid", rl(middleware.RateLimitTypeUser, 10, time.Second*30), api_team.GetMembers)
		guildAuthApiAdmin.POST("/team", rl(middleware.RateLimitTypeUser, 10, time.Minute), api_team.CreateTeam)
		guildAuthApiAdmin.PUT("/team/:teamid/:snowflake", rl(middleware.RateLimitTypeGuild, 5, time.Second*10), api_team.AddMember)
		guildAuthApiAdmin.DELETE("/team/:teamid", api_team.DeleteTeam)
		guildAuthApiAdmin.DELETE("/team/:teamid/:snowflake", rl(middleware.RateLimitTypeGuild, 30, time.Minute), api_team.RemoveMember)
		guildAuthApiAdmin.GET("/team/:teamid/permissions", api_team.GetTeamPermissions)
		guildAuthApiAdmin.PATCH("/team/:teamid/permissions", rl(middleware.RateLimitTypeGuild, 20, time.Minute), api_team.UpdateTeamPermissions)

		guildAuthApiAdmin.GET("/staff-override", api_override.GetOverrideHandler)
		guildAuthApiAdmin.POST("/staff-override", api_override.CreateOverrideHandler)
		guildAuthApiAdmin.DELETE("/staff-override", api_override.DeleteOverrideHandler)

		guildAuthApiSupport.GET("/overview",
			rl(middleware.RateLimitTypeUser, 5, time.Second*30),
			rl(middleware.RateLimitTypeGuild, 10, time.Minute),
			api_overview.GetBasicOverviewHandler,
		)

		guildAuthApiSupport.GET("/analytics/overview",
			rl(middleware.RateLimitTypeUser, 5, time.Second*30),
			rl(middleware.RateLimitTypeGuild, 10, time.Minute),
			api_analytics.GetAnalyticsOverviewHandler,
		)
		guildAuthApiSupport.GET("/analytics/panels",
			rl(middleware.RateLimitTypeUser, 5, time.Second*30),
			rl(middleware.RateLimitTypeGuild, 10, time.Minute),
			api_analytics.GetAnalyticsPanelsHandler,
		)

		guildAuthApiAdmin.GET("/analytics/staff",
			rl(middleware.RateLimitTypeUser, 5, time.Second*30),
			rl(middleware.RateLimitTypeGuild, 10, time.Minute),
			api_analytics.GetAnalyticsStaffHandler,
		)
		guildAuthApiAdmin.GET("/analytics/staff/:userid",
			rl(middleware.RateLimitTypeUser, 5, time.Second*30),
			rl(middleware.RateLimitTypeGuild, 10, time.Minute),
			api_analytics.GetAnalyticsStaffDetailHandler,
		)

		guildAuthApiAdmin.POST("/audit-logs", api_audit.GetGuildAuditLogs)

		guildAuthApiAdmin.GET("/integrations/available", api_integrations.ListIntegrationsHandler)
		guildAuthApiAdmin.GET("/integrations/:integrationid", api_integrations.IsIntegrationActiveHandler)
		guildAuthApiAdmin.POST("/integrations/:integrationid",
			rl(middleware.RateLimitTypeUser, 10, time.Minute),
			rl(middleware.RateLimitTypeGuild, 10, time.Minute),
			rl(middleware.RateLimitTypeUser, 30, time.Minute*30),
			rl(middleware.RateLimitTypeGuild, 30, time.Minute*30),
			api_integrations.ActivateIntegrationHandler,
		)
		guildAuthApiAdmin.PATCH("/integrations/:integrationid", api_integrations.UpdateIntegrationSecretsHandler)
		guildAuthApiAdmin.DELETE("/integrations/:integrationid", api_integrations.RemoveIntegrationHandler)

		// KB articles
		guildAuthApiSupport.GET("/kb/articles", api_kb.ListArticlesHandler)
		guildAuthApiSupport.GET("/kb/articles/:articleId", api_kb.GetArticleHandler)
		guildAuthApiSupport.POST("/kb/articles",
			rl(middleware.RateLimitTypeUser, 10, time.Minute),
			rl(middleware.RateLimitTypeGuild, 15, time.Minute),
			api_kb.CreateArticleHandler,
		)
		guildAuthApiSupport.PATCH("/kb/articles/:articleId",
			rl(middleware.RateLimitTypeGuild, 30, time.Minute),
			api_kb.UpdateArticleHandler,
		)
		guildAuthApiSupport.DELETE("/kb/articles/:articleId",
			rl(middleware.RateLimitTypeGuild, 30, time.Minute),
			api_kb.DeleteArticleHandler,
		)
		guildAuthApiSupport.PATCH("/kb/reorder",
			rl(middleware.RateLimitTypeGuild, 60, time.Minute),
			api_kb.ReorderArticlesHandler,
		)

		// KB settings
		guildAuthApiAdmin.GET("/kb/settings", api_kb.GetKBSettingsHandler)
		guildAuthApiAdmin.PATCH("/kb/settings",
			rl(middleware.RateLimitTypeGuild, 10, time.Minute),
			api_kb.UpdateKBSettingsHandler,
		)

		// Onboarding
		guildAuthApiAdmin.GET("/onboarding", api_onboarding.GetOnboardingHandler)
		guildAuthApiAdmin.POST("/onboarding", api_onboarding.UpdateOnboardingHandler)
		guildAuthApiAdmin.GET("/gallery/featured", api_gallery.FeaturedHandler)

		// Gallery submissions (guild-scoped)
		guildAuthApiAdmin.POST("/gallery/submit/:panelid",
			rl(middleware.RateLimitTypeGuild, 5, time.Minute),
			api_gallery.SubmitHandler,
		)
		guildAuthApiAdmin.GET("/gallery/submissions", api_gallery.SubmissionsHandler)
		guildAuthApiAdmin.PUT("/gallery/submissions/:listingId", api_gallery.ResubmitHandler)
		guildAuthApiAdmin.DELETE("/gallery/submissions/:listingId", api_gallery.WithdrawHandler)
		guildAuthApiAdmin.POST("/gallery/import/:listingId",
			rl(middleware.RateLimitTypeGuild, 10, time.Minute),
			api_gallery.ImportHandler,
		)
		guildAuthApiAdmin.POST("/gallery/submit-tag/:tagid",
			rl(middleware.RateLimitTypeGuild, 5, time.Minute),
			api_gallery.SubmitTagHandler,
		)
		guildAuthApiAdmin.POST("/gallery/submit-form/:formid",
			rl(middleware.RateLimitTypeGuild, 5, time.Minute),
			api_gallery.SubmitFormHandler,
		)
		guildAuthApiAdmin.POST("/gallery/import-tag/:listingId",
			rl(middleware.RateLimitTypeGuild, 10, time.Minute),
			api_gallery.ImportTagHandler,
		)
		guildAuthApiAdmin.POST("/gallery/import-form/:listingId",
			rl(middleware.RateLimitTypeGuild, 10, time.Minute),
			api_gallery.ImportFormHandler,
		)

		// KB categories
		guildAuthApiSupport.GET("/kb/categories", api_kb.ListCategoriesHandler)
		guildAuthApiSupport.POST("/kb/categories",
			rl(middleware.RateLimitTypeUser, 10, time.Minute),
			rl(middleware.RateLimitTypeGuild, 15, time.Minute),
			api_kb.CreateCategoryHandler,
		)
		guildAuthApiSupport.PATCH("/kb/categories/:catId",
			rl(middleware.RateLimitTypeGuild, 30, time.Minute),
			api_kb.UpdateCategoryHandler,
		)
		guildAuthApiSupport.DELETE("/kb/categories/:catId",
			rl(middleware.RateLimitTypeGuild, 30, time.Minute),
			api_kb.DeleteCategoryHandler,
		)
	}

	userGroup := router.Group("/user", middleware.VerifyXTicketsHeader, middleware.AuthenticateToken, middleware.UpdateLastSeen)
	{
		userGroup.POST("/guilds/reload", api.ReloadGuildsHandler)
		userGroup.GET("/guilds/invitable", api.GetInvitableGuildsHandler)
		userGroup.GET("/permission-level", api.GetPermissionLevel)

		// User settings
		userGroup.GET("/feature-flags", api_user.GetFeatureFlags)
		userGroup.GET("/settings", api_user.GetSettings)
		userGroup.PUT("/settings/email", api_user.UpdateEmail)
		userGroup.DELETE("/settings/email", api_user.DeleteEmail)
		userGroup.GET("/settings/notifications", api_user.GetNotificationPreferences)
		userGroup.PUT("/settings/notifications", api_user.UpdateNotificationPreferences)
		userGroup.POST("/settings/verify-email", rl(middleware.RateLimitTypeUser, 5, time.Minute), api_user.VerifyEmail)
		userGroup.POST("/settings/resend-verification", rl(middleware.RateLimitTypeUser, 3, 5*time.Minute), api_user.ResendVerification)

		// Notifications
		userGroup.GET("/notifications", api_user.ListNotifications)
		userGroup.GET("/notifications/unread-count", rl(middleware.RateLimitTypeUser, 10, 30*time.Second), api_user.UnreadCount)
		userGroup.POST("/notifications/:id/read", api_user.MarkNotificationRead)
		userGroup.POST("/notifications/read-all", api_user.MarkAllNotificationsRead)

		userGroup.GET("/gdpr", rl(middleware.RateLimitTypeUser, 20, time.Minute), api_gdpr.GetStatus)
		userGroup.GET("/gdpr/requests", rl(middleware.RateLimitTypeUser, 60, time.Minute), api_gdpr.ListRequests)
		userGroup.POST("/gdpr/requests", rl(middleware.RateLimitTypeUser, 5, time.Minute), api_gdpr.CreateRequest)
		userGroup.GET("/gdpr/exports/:id/download", rl(middleware.RateLimitTypeUser, 10, time.Minute), api_gdpr.DownloadExport)

		{
			whitelabelGroup := userGroup.Group("/whitelabel", middleware.VerifyWhitelabel(true))

			whitelabelGroup.GET("/", api_whitelabel.WhitelabelGet)
			whitelabelGroup.GET("/errors", api_whitelabel.WhitelabelGetErrors)
			whitelabelGroup.POST("/resync", rl(middleware.RateLimitTypeUser, 5, time.Minute), api_whitelabel.WhitelabelResync())
			whitelabelGroup.DELETE("/", api_whitelabel.WhitelabelDelete)

			whitelabelGroup.POST("/", rl(middleware.RateLimitTypeUser, 5, time.Minute), api_whitelabel.WhitelabelPost())
			whitelabelGroup.POST("/status", rl(middleware.RateLimitTypeUser, 1, time.Second*5), api_whitelabel.WhitelabelStatusPost)
			whitelabelGroup.DELETE("/status", rl(middleware.RateLimitTypeUser, 1, time.Second*5), api_whitelabel.WhitelabelStatusDelete)
		}
	}

	adminBase := apiGroup.Group("/admin", middleware.RequireAdminTier(admin.AdminTierHelper))
	{
		// Helper-accessible (read-only)
		adminBase.GET("/server-blacklist", admin_serverblacklist.ListHandler)
		adminBase.GET("/gallery", admin_gallery.ListHandler)

		// Admin-tier routes
		adminTier := adminBase.Group("", middleware.RequireAdminTier(admin.AdminTierAdmin))
		{
			adminTier.GET("/bot-staff", botstaff.ListBotStaffHandler)
			adminTier.POST("/bot-staff/:userid", botstaff.AddBotStaffHandler)
			adminTier.PUT("/bot-staff/:userid", botstaff.UpdateBotStaffHandler)
			adminTier.DELETE("/bot-staff/:userid", botstaff.RemoveBotStaffHandler)
			adminTier.GET("/premium-keys", admin_premiumkeys.ListPremiumKeysHandler)
			adminTier.POST("/premium-keys/generate", admin_premiumkeys.GenerateHandler)

			adminTier.POST("/audit-logs", api_audit.GetStaffAuditLogs)

			adminTier.POST("/gallery/:id/approve", admin_gallery.ApproveHandler)
			adminTier.POST("/gallery/:id/reject", admin_gallery.RejectHandler)
			adminTier.PUT("/gallery/:id", admin_gallery.UpdateHandler)
			adminTier.DELETE("/gallery/:id", admin_gallery.RemoveHandler)

			adminTier.POST("/server-blacklist/:guildid", admin_serverblacklist.AddHandler)

			adminTier.GET("/submission-blacklist/gallery", admin_submissionblacklist.ListHandler(dbmodel.SubmissionFeatureGallery))
			adminTier.POST("/submission-blacklist/gallery/:type/:targetid", admin_submissionblacklist.AddHandler(dbmodel.SubmissionFeatureGallery))

			adminTier.GET("/skus", admin_skus.ListHandler)

			adminTier.GET("/affiliate", admin_affiliate.ListHandler)
			adminTier.GET("/affiliate/:id/referrals", admin_affiliate.ReferralsHandler)
			adminTier.GET("/affiliate/flagged", admin_affiliate.FlaggedHandler)

			adminTier.GET("/analytics/usage", admin_analytics_api.GetUsageHandler)
			adminTier.GET("/analytics/adoption", admin_analytics_api.GetAdoptionHandler)
			adminTier.GET("/analytics/retention", admin_analytics_api.GetRetentionHandler)
			adminTier.GET("/analytics/config-patterns", admin_analytics_api.GetConfigPatternsHandler)

			// Feature flags: read-only. Mutations (create, toggle, rule edits) stay
			// owner-only below, since a toggle is effectively a kill switch.
			adminTier.GET("/feature-flags", admin_featureflags.ListHandler)
			adminTier.GET("/feature-flags/experiments", admin_featureflags.ListExperimentsHandler)
		}

		// Owner-only routes
		ownerTier := adminBase.Group("", middleware.RequireAdminTier(admin.AdminTierOwner))
		{
			ownerTier.PUT("/bot-staff/:userid/global-view", botstaff.SetGlobalViewHandler)
			ownerTier.GET("/entitlements", admin_entitlements.ListEntitlementsHandler)
			ownerTier.GET("/global-blacklist", admin_globalblacklist.ListHandler)
			ownerTier.POST("/global-blacklist/:userid", admin_globalblacklist.AddHandler)
			ownerTier.DELETE("/global-blacklist/:userid", admin_globalblacklist.RemoveHandler)
			ownerTier.DELETE("/server-blacklist/:guildid", admin_serverblacklist.RemoveHandler)
			ownerTier.DELETE("/submission-blacklist/gallery/:type/:targetid", admin_submissionblacklist.RemoveHandler(dbmodel.SubmissionFeatureGallery))
			ownerTier.GET("/submission-blacklist/integrations", admin_submissionblacklist.ListHandler(dbmodel.SubmissionFeatureIntegrations))
			ownerTier.POST("/submission-blacklist/integrations/:type/:targetid", admin_submissionblacklist.AddHandler(dbmodel.SubmissionFeatureIntegrations))
			ownerTier.DELETE("/submission-blacklist/integrations/:type/:targetid", admin_submissionblacklist.RemoveHandler(dbmodel.SubmissionFeatureIntegrations))
			ownerTier.POST("/skus", admin_skus.CreateHandler)
			ownerTier.PUT("/skus/:skuid", admin_skus.UpdateHandler)
			ownerTier.DELETE("/skus/:skuid", admin_skus.DeleteHandler)
			ownerTier.GET("/polar-products", admin_polarproducts.ListHandler)
			ownerTier.GET("/polar-products/lookup", admin_polarproducts.LookupHandler)
			ownerTier.POST("/polar-products", admin_polarproducts.CreateHandler)
			ownerTier.PUT("/polar-products/:productid", admin_polarproducts.UpdateHandler)
			ownerTier.DELETE("/polar-products/:productid", admin_polarproducts.DeleteHandler)

			ownerTier.GET("/integrations", admin_integrations.ListIntegrationsHandler)
			ownerTier.GET("/integrations/:integrationid", admin_integrations.GetIntegrationDetailHandler)
			ownerTier.POST("/integrations/:integrationid/approve", admin_integrations.ApproveIntegrationHandler)
			ownerTier.POST("/integrations/:integrationid/reject", admin_integrations.RejectIntegrationHandler)
			ownerTier.POST("/integrations/:integrationid/unapprove", admin_integrations.UnapproveIntegrationHandler)

			ownerTier.POST("/affiliate", admin_affiliate.CreateHandler)
			ownerTier.POST("/affiliate/:id/approve", admin_affiliate.ApproveHandler)
			ownerTier.POST("/affiliate/:id/revoke", admin_affiliate.RevokeHandler)
			ownerTier.PUT("/affiliate/:id/rates", admin_affiliate.UpdateRatesHandler)
			ownerTier.PUT("/affiliate/:id/code", admin_affiliate.UpdateCodeHandler)
			ownerTier.POST("/affiliate/referrals/:id/void", admin_affiliate.VoidHandler)

			// Feature flags. The atomic per-environment toggle is the kill switch.
			// Rule authoring stays in GrowthBook's own UI. Reads are admin-tier, above.
			ownerTier.POST("/feature-flags", admin_featureflags.CreateHandler)
			ownerTier.POST("/feature-flags/:key/toggle", admin_featureflags.ToggleHandler)
			ownerTier.PUT("/feature-flags/:key/environments/:environment/rules", admin_featureflags.UpdateRulesHandler)

			ownerTier.POST("/utilities/commands/main", rl(middleware.RateLimitTypeUser, 3, time.Minute), admin_utilities.RecreateMainCommands())
			ownerTier.POST("/utilities/commands/whitelabel/all", rl(middleware.RateLimitTypeUser, 2, time.Minute), admin_utilities.RecreateAllWhitelabelCommands())
			ownerTier.GET("/utilities/commands/whitelabel/all/status", admin_utilities.WhitelabelRecreateStatusHandler())
		}
	}

	srv := &nethttp.Server{
		Addr:    config.Conf.Server.Host,
		Handler: router,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != nethttp.ErrServerClosed {
			panic(err)
		}
	}()

	return srv
}

func rl(rlType middleware.RateLimitType, limit int, period time.Duration) func(*gin.Context) {
	return middleware.CreateRateLimiter(rlType, limit, period)
}
