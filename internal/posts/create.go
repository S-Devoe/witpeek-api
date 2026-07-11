package posts

import (
	"context"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Create a new post
// @Description Allows the logged-in user to create a new post
// @Tags posts
// @Produce json
// @Param body body CreatePostRequest true "Post creation request"
// @Success 201 {object} CreatePostResponse "Post created successfully"
// @Security BearerAuth
// @Router /posts [post]
func (h *PostHandler) CreatePostHandler(ctx *fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	var req CreatePostRequest

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}
	genId, err := helpers.GenerateULID()
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	v := validator.New()
	validateCreatePostRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	// Derive the state-level location code (e.g. US-TX, NG-LA) from the
	// post's coordinates so feed bucketing doesn't depend on the value the
	// client sends. The client-supplied code is kept as a fallback when the
	// coordinates can't be resolved.
	locationCode := req.LocationCode
	if h.Deps.Geocoder != nil {
		if loc, geoErr := h.Deps.Geocoder.ReverseGeocode(req.Latitude, req.Longitude); geoErr == nil && loc.StateCode != "" {
			locationCode = loc.StateCode
		}
	}

	arg := db.CreatePostParams{
		ID:           genId.String(),
		AuthorID:     accessTokenPayload.Sub,
		Content:      helpers.StringOrNilToPGText(req.Content),
		Longitude:    req.Longitude,
		Latitude:     req.Latitude,
		LocationCode: locationCode,
	}

	if mediaJSON, err := MarshalMediaData(req.MediaData); err == nil {
		arg.MediaData = mediaJSON
	}

	goCtx, cancel := context.WithTimeout(ctx.Context(), constants.DefaultContextTimeout)
	defer cancel()

	post, err := h.Deps.Store.CreatePost(goCtx, arg)
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	// Increment author's post count via RabbitMQ
	h.enqueuePostCountUpdate(goCtx, post.AuthorID, "user_post_count_increment")

	// Invalidate author's posts cache (new post created)
	if err := h.InvalidateAuthorPostsCache(goCtx, post.AuthorID); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"author_id": post.AuthorID,
			"action":    "invalidate_author_cache_on_create",
		})
	}

	// Get author info for notifications
	author, err := h.Deps.Store.GetUserByID(goCtx, post.AuthorID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id": post.AuthorID,
			"action":  "get_author_for_post_notification",
		})
	} else {
		// Enqueue notification for nearby users
		authorName := author.Name.String
		if !author.Name.Valid {
			authorName = "Unknown User"
		}
		err = h.NotificationEnqueuer.EnqueuePostNotification(
			goCtx,
			post.ID,
			post.AuthorID,
			authorName,
			float64(req.Latitude),
			float64(req.Longitude),
		)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"post_id":   post.ID,
				"author_id": post.AuthorID,
				"action":    "enqueue_post_notification",
			})
		}
	}

	incidentId, _ := helpers.GenerateULID()

	incident, err := h.Deps.Store.CreateIncidentResponseSettings(goCtx, db.CreateIncidentResponseSettingsParams{
		ID:         incidentId.String(),
		SourceType: db.IncidentSourceTypePost,
		SourceID:   post.ID,
		AuthorID:   post.AuthorID,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "error creating incident response settings",
		})
	}

	mediaData, err := UnmarshalMediaData(post.MediaData)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "error unmarshalling media data",
		})
	}

	return responses.CreatedResponse(ctx, &CreatePostResponse{
		ID:                 post.ID,
		AuthorID:           post.AuthorID,
		Content:            helpers.PGTextToStringOrNil(post.Content),
		LocationCode:       post.LocationCode,
		MediaData:          mediaData,
		CreatedAt:          post.CreatedAt,
		IncidentResponseID: &incident.ID,
	}, "Post created successfully")
}
