package api

import (
	"context"
	"errors"
	"net/http"

	cache2 "github.com/TicketsBot-cloud/gdl/cache"
	"github.com/gin-gonic/gin"
	"github.com/ticketsbot-cloud/dashboard/backend/app"
	"github.com/ticketsbot-cloud/dashboard/backend/botcontext"
	dbclient "github.com/ticketsbot-cloud/dashboard/backend/database"
	"github.com/ticketsbot-cloud/dashboard/backend/rpc/cache"
	"github.com/ticketsbot-cloud/dashboard/backend/utils"
)

const pageLimit = 15

type transcriptLabelData struct {
	LabelId int    `json:"label_id"`
	Name    string `json:"name"`
	Colour  int32  `json:"colour"`
}

type transcriptMetadata struct {
	TicketId      int                   `json:"ticket_id"`
	PanelId       *int                  `json:"panel_id"`
	Username      string                `json:"username"`
	CloseReason   *string               `json:"close_reason"`
	ClosedBy      *uint64               `json:"closed_by"`
	Rating        *uint8                `json:"rating"`
	HasTranscript bool                  `json:"has_transcript"`
	Labels        []transcriptLabelData `json:"labels"`
}

type paginatedTranscripts struct {
	Transcripts []transcriptMetadata `json:"transcripts"`
	TotalCount  int                  `json:"total_count"`
	TotalPages  int                  `json:"total_pages"`
	CurrentPage int                  `json:"current_page"`
	IsOwner     bool                 `json:"is_owner"`
}

func emptyTranscriptPage(page int) paginatedTranscripts {
	if page == 0 {
		page = 1
	}

	return paginatedTranscripts{
		Transcripts: []transcriptMetadata{},
		TotalCount:  0,
		TotalPages:  1,
		CurrentPage: page,
	}
}

func ListTranscripts(ctx *gin.Context) {
	guildId := ctx.Keys["guildid"].(uint64)
	userId := ctx.Keys["userid"].(uint64)

	var queryOptions wrappedQueryOptions
	if err := ctx.ShouldBindJSON(&queryOptions); err != nil {
		ctx.JSON(400, utils.ErrorStr("Invalid request data. Please check your input and try again."))
		return
	}

	opts, err := queryOptions.toQueryOptions(guildId)
	if err != nil {
		if errors.Is(err, errUsernameNotFound) {
			currentPage := queryOptions.Page
			if currentPage == 0 {
				currentPage = 1
			}

			ctx.JSON(200, paginatedTranscripts{
				Transcripts: []transcriptMetadata{},
				TotalCount:  0,
				TotalPages:  1,
				CurrentPage: currentPage,
				IsOwner:     isCachedOwner(ctx, guildId, userId),
			})
		} else if errors.Is(err, errUsernameTooLong) {
			ctx.JSON(400, utils.ErrorStr("Invalid request data. Please check your input and try again."))
		} else {
			ctx.JSON(500, utils.ErrorStr("Unable to connect to Discord. Please try again later."))
		}
		return
	}

	allPanels, panelIds, err := utils.GetPanelAccess(ctx, guildId, userId)
	if err != nil {
		_ = ctx.AbortWithError(http.StatusInternalServerError, app.NewError(err, "Failed to check user permissions"))
		return
	}

	if !allPanels {
		if len(panelIds) == 0 {
			ctx.JSON(200, emptyTranscriptPage(queryOptions.Page))
			return
		}

		opts.FilterByPanelIds = panelIds
	}

	tickets, err := dbclient.Client.Tickets.GetByOptions(ctx, opts)
	if err != nil {
		ctx.JSON(500, utils.ErrorStr("Invalid request data. Please check your input and try again."))
		return
	}

	botContext, err := botcontext.ContextForGuild(guildId)
	if err != nil {
		ctx.JSON(500, utils.ErrorStr("Unable to connect to Discord. Please try again later."))
		return
	}

	// Create a mapping user_id -> username so we can skip duplicates
	usernames := make(map[uint64]string)
	for _, ticket := range tickets {
		if _, ok := usernames[ticket.UserId]; ok {
			continue // don't fetch again
		}

		// check cache, for some reason botContext.GetUser doesn't do this
		user, err := cache.Instance.GetUser(context.Background(), ticket.UserId)
		if err == nil {
			usernames[ticket.UserId] = user.Username
		} else if errors.Is(err, cache2.ErrNotFound) {
			user, err = botContext.GetUser(context.Background(), ticket.UserId)
			if err != nil { // TODO: Log
				usernames[ticket.UserId] = "Unknown User"
			} else {
				usernames[ticket.UserId] = user.Username
			}
		} else {
			ctx.JSON(500, utils.ErrorStr("Failed to fetch records. Please try again."))
			return
		}
	}

	// Get ratings
	ticketIds := make([]int, len(tickets))
	for i, ticket := range tickets {
		ticketIds[i] = ticket.Id
	}

	ratings, err := dbclient.Client.ServiceRatings.GetMulti(ctx, guildId, ticketIds)
	if err != nil {
		ctx.JSON(500, utils.ErrorStr("Failed to fetch records. Please try again."))
		return
	}

	// Get close reasons
	closeReasons, err := dbclient.Client.CloseReason.GetMulti(ctx, guildId, ticketIds)
	if err != nil {
		ctx.JSON(500, utils.ErrorStr("Failed to fetch records. Please try again."))
		return
	}

	// Get label assignments
	labelAssignments, err := dbclient.Client.TicketLabelAssignments.GetByTickets(ctx, guildId, ticketIds)
	if err != nil {
		ctx.JSON(500, utils.ErrorStr("Failed to fetch records. Please try again."))
		return
	}

	// Get all guild labels for name resolution
	allLabels, err := dbclient.Client.TicketLabels.GetByGuild(ctx, guildId)
	if err != nil {
		ctx.JSON(500, utils.ErrorStr("Failed to fetch records. Please try again."))
		return
	}

	labelMap := make(map[int]transcriptLabelData)
	for _, l := range allLabels {
		labelMap[l.LabelId] = transcriptLabelData{
			LabelId: l.LabelId,
			Name:    l.Name,
			Colour:  l.Colour,
		}
	}

	transcripts := make([]transcriptMetadata, len(tickets))
	for i, ticket := range tickets {
		transcript := transcriptMetadata{
			TicketId:      ticket.Id,
			PanelId:       ticket.PanelId,
			Username:      usernames[ticket.UserId],
			HasTranscript: ticket.HasTranscript,
		}

		if v, ok := ratings[ticket.Id]; ok {
			transcript.Rating = &v
		}

		if v, ok := closeReasons[ticket.Id]; ok {
			transcript.CloseReason = v.Reason
			transcript.ClosedBy = v.ClosedBy
		}

		if assignedIds, ok := labelAssignments[ticket.Id]; ok {
			for _, lid := range assignedIds {
				if ld, exists := labelMap[lid]; exists {
					transcript.Labels = append(transcript.Labels, ld)
				}
			}
		}
		if transcript.Labels == nil {
			transcript.Labels = []transcriptLabelData{}
		}

		transcripts[i] = transcript
	}

	// Get total count for pagination
	totalCount, err := dbclient.Client.Tickets.CountByOptions(ctx, opts)
	if err != nil {
		ctx.JSON(500, utils.ErrorStr("Failed to fetch total count. Please try again."))
		return
	}

	// Calculate total pages
	totalPages := (totalCount + pageLimit - 1) / pageLimit
	if totalPages == 0 {
		totalPages = 1 // At least 1 page even if empty
	}

	// Get current page from query options
	currentPage := queryOptions.Page
	if currentPage == 0 {
		currentPage = 1
	}

	response := paginatedTranscripts{
		Transcripts: transcripts,
		TotalCount:  totalCount,
		TotalPages:  totalPages,
		CurrentPage: currentPage,
		IsOwner:     isCachedOwner(ctx, guildId, userId),
	}

	ctx.JSON(200, response)
}

func isCachedOwner(ctx context.Context, guildId, userId uint64) bool {
	botContext, err := botcontext.ContextForGuild(guildId)
	if err != nil {
		return false
	}

	ownerId, err := botContext.GetGuildOwner(ctx, guildId)
	return err == nil && ownerId == userId
}
