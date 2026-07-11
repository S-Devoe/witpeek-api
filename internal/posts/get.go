package posts

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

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

type GetAllPostsResponse struct {
	Results    []PostResponse `json:"results"`
	HasMore    bool           `json:"hasMore"`
	NextCursor string         `json:"nextCursor,omitempty"`
}

// @Summary Get paginated posts
// @Description Retrieves posts with pagination support using cursor-based pagination and geo-based filtering.
// @Description The user's state and country are derived server-side from latitude/longitude.
// @Description postType=local returns posts in the user's state (e.g. Texas, Lagos).
// @Description postType=national returns posts in the same country but in other states.
// @Description postType=international returns posts from other countries.
// @Tags posts
// @Accept json
// @Produce json
// @Param postType query string true "Filter by post type (local, national, international)"
// @Param latitude query float64 true "User's current latitude"
// @Param longitude query float64 true "User's current longitude"
// @Param countryCode query string true "User's current country code (e.g. NG, US)"
// @Param cursor query string false "Cursor for pagination (ULID of last post)"
// @Success 200 {object} GetAllPostsResponse "Posts retrieved successfully"
// @Security BearerAuth
// @Router /posts [get]
func (h *PostHandler) GetAllPostsHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	loggedInUserId := accessTokenPayload.Sub

	cursor := c.Query("cursor", "")
	postType := strings.TrimSpace(c.Query("postType", "local"))
	countryCode := strings.TrimSpace(c.Query("countryCode", ""))
	limit := 10

	// Parse latitude and longitude from query params
	latStr := c.Query("latitude", "0")
	lngStr := c.Query("longitude", "0")
	latitude, _ := strconv.ParseFloat(latStr, 64)
	longitude, _ := strconv.ParseFloat(lngStr, 64)

	v := validator.New()
	validateGetPaginatedPostsParams(v, postType, &cursor, latitude, longitude, countryCode)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Derive the viewer's state (e.g. US-TX, NG-LA) and country from their
	// coordinates. Posts store the same state-level location_code, so local =
	// same state, national = same country but another state. The radius is
	// only used as a fallback when the state can't be resolved.
	stateCode, resolvedCountryCode := h.ResolveViewerLocation(latitude, longitude, countryCode)
	radius := LocalRadius(resolvedCountryCode)

	var postResponses []PostResponse = []PostResponse{}
	var fetchErr error

	switch postType {
	case "local":
		posts, err := h.Deps.Store.GetLocalPosts(goCtx, db.GetLocalPostsParams{
			CurrentUserID: helpers.StringToPGText(loggedInUserId),
			StateCode:     stateCode,
			Longitude:     longitude,
			Latitude:      latitude,
			Radius:        radius,
			Cursor:        cursor,
			Limit:         int32(limit) + 1,
		})
		fetchErr = err
		if err == nil {
			for _, post := range posts {
				mediaData, _ := UnmarshalMediaData(post.MediaData)
				postResponses = append(postResponses, PostResponse{
					ID:                post.ID,
					AuthorID:          post.AuthorID,
					Content:           helpers.PGTextToStringOrNil(post.Content),
					MediaData:         mediaData,
					LocationCode:      post.LocationCode,
					Latitude:          post.Latitude,
					Longitude:         post.Longitude,
					LikesCount:        post.LikesCount,
					CommentsCount:     post.CommentsCount,
					ViewsCount:        post.ViewsCount,
					IsPinned:          post.IsPinned,
					IsEdited:          post.IsEdited,
					EditedAt:          helpers.PGTimestamptzToTimeOrNil(post.EditedAt),
					CreatedAt:         post.CreatedAt,
					DeletedAt:         helpers.PGTimestamptzToTimeOrNil(post.DeletedAt),
					IsLiked:           post.IsLiked,
					AuthorName:        helpers.PGTextToStringOrNil(post.AuthorName),
					AuthorUsername:    helpers.PGTextToStringOrNil(post.AuthorUsername),
					AuthorImageUrl:    helpers.PGTextToStringOrNil(post.AuthorImageUrl),
					AuthorProfileType: post.AuthorProfileType,
				})
			}
		}
	case "national":
		posts, err := h.Deps.Store.GetNationalPosts(goCtx, db.GetNationalPostsParams{
			CurrentUserID: helpers.StringToPGText(loggedInUserId),
			CountryCode:   resolvedCountryCode,
			StateCode:     stateCode,
			Longitude:     longitude,
			Latitude:      latitude,
			Radius:        radius,
			Cursor:        cursor,
			Limit:         int32(limit) + 1,
		})
		fetchErr = err
		if err == nil {
			for _, post := range posts {
				mediaData, _ := UnmarshalMediaData(post.MediaData)
				postResponses = append(postResponses, PostResponse{
					ID:                post.ID,
					AuthorID:          post.AuthorID,
					Content:           helpers.PGTextToStringOrNil(post.Content),
					MediaData:         mediaData,
					LocationCode:      post.LocationCode,
					Latitude:          post.Latitude,
					Longitude:         post.Longitude,
					LikesCount:        post.LikesCount,
					CommentsCount:     post.CommentsCount,
					ViewsCount:        post.ViewsCount,
					IsPinned:          post.IsPinned,
					IsEdited:          post.IsEdited,
					EditedAt:          helpers.PGTimestamptzToTimeOrNil(post.EditedAt),
					CreatedAt:         post.CreatedAt,
					DeletedAt:         helpers.PGTimestamptzToTimeOrNil(post.DeletedAt),
					IsLiked:           post.IsLiked,
					AuthorName:        helpers.PGTextToStringOrNil(post.AuthorName),
					AuthorUsername:    helpers.PGTextToStringOrNil(post.AuthorUsername),
					AuthorImageUrl:    helpers.PGTextToStringOrNil(post.AuthorImageUrl),
					AuthorProfileType: post.AuthorProfileType,
				})
			}
		}
	case "international":
		posts, err := h.Deps.Store.GetInternationalPosts(goCtx, db.GetInternationalPostsParams{
			CurrentUserID: helpers.StringToPGText(loggedInUserId),
			CountryCode:   resolvedCountryCode,
			Cursor:        cursor,
			Limit:         int32(limit) + 1,
		})
		fetchErr = err
		if err == nil {
			for _, post := range posts {
				mediaData, _ := UnmarshalMediaData(post.MediaData)
				postResponses = append(postResponses, PostResponse{
					ID:                post.ID,
					AuthorID:          post.AuthorID,
					Content:           helpers.PGTextToStringOrNil(post.Content),
					MediaData:         mediaData,
					LocationCode:      post.LocationCode,
					Latitude:          post.Latitude,
					Longitude:         post.Longitude,
					LikesCount:        post.LikesCount,
					CommentsCount:     post.CommentsCount,
					ViewsCount:        post.ViewsCount,
					IsPinned:          post.IsPinned,
					IsEdited:          post.IsEdited,
					EditedAt:          helpers.PGTimestamptzToTimeOrNil(post.EditedAt),
					CreatedAt:         post.CreatedAt,
					DeletedAt:         helpers.PGTimestamptzToTimeOrNil(post.DeletedAt),
					IsLiked:           post.IsLiked,
					AuthorName:        helpers.PGTextToStringOrNil(post.AuthorName),
					AuthorUsername:    helpers.PGTextToStringOrNil(post.AuthorUsername),
					AuthorImageUrl:    helpers.PGTextToStringOrNil(post.AuthorImageUrl),
					AuthorProfileType: post.AuthorProfileType,
				})
			}
		}
	}

	if fetchErr != nil {
		h.Deps.Logger.PrintError(fmt.Errorf("Failed to get posts"),
			map[string]string{
				"userId":   loggedInUserId,
				"postType": postType,
				"error":    fetchErr.Error(),
			},
		)
		return responses.ServerError(c, fmt.Errorf("Failed to fetch posts"))
	}

	hasMore := false
	nextCursor := ""
	if int32(len(postResponses)) > int32(limit) {
		hasMore = true
		postResponses = postResponses[:limit]
	}
	if len(postResponses) > 0 && hasMore {
		nextCursor = postResponses[len(postResponses)-1].ID
	}

	// Overlay real-time like counts from Redis (source of truth) over the DB values.
	h.overlayRedisLikeCounts(goCtx, postResponses)

	return responses.OKResponse(c, GetAllPostsResponse{
		Results:    postResponses,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}

// @Summary Get post by ID
// @Description Retrieves a specific post by its ID
// @Tags posts
// @Accept json
// @Produce json
// @Param postId path string true "ID of the post to retrieve"
// @Success 200 {object} PostResponse "Post retrieved successfully"
// @Security BearerAuth
// @Router /posts/{postId} [get]
func (h *PostHandler) GetPostByIdHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	loggedInUserId := accessTokenPayload.Sub

	postID := c.Params("postId", "")

	v := validator.New()
	validateGetPostByIdParams(v, postID)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()
	_, err := h.Deps.Store.GetUserByIdOrEmailorFullPhoneNumber(goCtx, db.GetUserByIdOrEmailorFullPhoneNumberParams{ID: loggedInUserId})

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error retrieving user profile",
		})
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Unauthorized logged-in user")
		}
		return responses.ServerError(c, err)
	}

	// Try to get from cache first
	cachedPost, found, cacheErr := h.getCachedSinglePost(goCtx, postID, loggedInUserId)
	if cacheErr != nil {
		h.Deps.Logger.PrintError(cacheErr, map[string]string{
			"error":   cacheErr.Error(),
			"message": "Error retrieving cached post",
			"post_id": postID,
		})
		// Continue to database fetch on cache error
	}

	if found {
		// The cached response may have stale likes/comments/views counts.
		// Fetch the latest counts from DB + Redis so the single-post view
		// is always consistent with the list endpoints.
		h.refreshPostCounts(goCtx, cachedPost, loggedInUserId)
		return responses.OKResponse(c, cachedPost)
	}

	// Cache miss - fetch from database
	post, err := h.Deps.Store.GetPostByID(goCtx, db.GetPostByIDParams{
		ID:            postID,
		CurrentUserID: helpers.StringToPGText(loggedInUserId),
	})
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Post not found")
		}
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error retrieving post",
		})
		return responses.ServerError(c, err)
	}

	mediaData, err := UnmarshalMediaData(post.MediaData)
	if err != nil {
		mediaData = nil
	}

	postResponse := &PostResponse{
		ID:                post.ID,
		AuthorID:          post.AuthorID,
		AuthorName:        helpers.PGTextToStringOrNil(post.AuthorName),
		AuthorUsername:    helpers.PGTextToStringOrNil(post.AuthorUsername),
		AuthorImageUrl:    helpers.PGTextToStringOrNil(post.AuthorImageUrl),
		AuthorProfileType: post.AuthorProfileType,
		Content:           helpers.PGTextToStringOrNil(post.Content),
		MediaData:         mediaData,
		LocationCode:      post.LocationCode,
		Latitude:          post.Latitude,
		Longitude:         post.Longitude,
		LikesCount:        post.LikesCount,
		CommentsCount:     post.CommentsCount,
		ViewsCount:        post.ViewsCount,
		IsPinned:          post.IsPinned,
		IsEdited:          post.IsEdited,
		EditedAt:          helpers.PGTimestamptzToTimeOrNil(post.EditedAt),
		CreatedAt:         post.CreatedAt,
		DeletedAt:         helpers.PGTimestamptzToTimeOrNil(post.DeletedAt),
		IsLiked:           post.IsLiked,
	}

	// Overlay the real-time Redis like count before caching so the
	// cached copy starts with an accurate value.
	h.overlayRedisLikeCountSingle(goCtx, postResponse)

	// Cache the result
	if cacheErr := h.cacheSinglePost(goCtx, postID, loggedInUserId, postResponse); cacheErr != nil {
		h.Deps.Logger.PrintError(cacheErr, map[string]string{
			"error":   cacheErr.Error(),
			"message": "Error caching single post",
			"post_id": postID,
		})
		// Don't fail the request on cache error
	}

	return responses.OKResponse(c, postResponse)
}

// @Summary Get posts by author ID
// @Description Retrieves posts created by a specific author
// @Tags posts
// @Accept json
// @Produce json
// @Param authorId path string true "ID of the author whose posts to retrieve"
// @Param limit query int false "Number of users to retrieve (default: 10, max: 100)"
// @Param page query int false "Page number for pagination (default: 1)"
// @Success 200 {array} PostResponse "Posts retrieved successfully"
// @Security BearerAuth
// @Router /posts/author/{authorId} [get]
func (h *PostHandler) GetPostsByAuthorIdHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	loggedInUserId := accessTokenPayload.Sub

	authorID := c.Params("authorId", "")

	v := validator.New()
	validations.ValidateIdParam(v, authorID)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	postCount, err := h.Deps.Store.PostsByAuthorIDCount(goCtx, authorID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error retrieving post count",
		})
		return responses.ServerError(c, err)
	}

	paginationParams, err := helpers.GetPaginationParamsWithCap(c, int(postCount))
	if err != nil {
		return responses.BadRequest(c, fmt.Errorf("Invalid pagination parameters: %w", err))
	}

	// Only use cache for first page (most common access pattern)
	isFirstPage := paginationParams.Page == 1

	if isFirstPage {
		// Try to get from cache first
		cachedPosts, found, err := h.getCachedAuthorPosts(goCtx, authorID, loggedInUserId, paginationParams.Limit)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":     err.Error(),
				"message":   "Error retrieving cached posts",
				"author_id": authorID,
			})
			// Continue to database fetch on cache error
		}

		if found {
			// Overlay real-time Redis like counts even on a cache hit.
			h.overlayRedisLikeCounts(goCtx, cachedPosts)
			return responses.SendPaginatedResponse(c, fiber.StatusOK, cachedPosts, paginationParams.Page, paginationParams.Limit, paginationParams.MaxPages, "author posts fetched successfully")
		}
	}

	// Cache miss or non-cacheable request - fetch from database
	posts, err := h.Deps.Store.GetPostsByAuthorID(goCtx, db.GetPostsByAuthorIDParams{
		AuthorID:      authorID,
		CurrentUserID: helpers.StringToPGText(loggedInUserId),
		Limit:         paginationParams.Limit,
		Offset:        paginationParams.Offset,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error retrieving posts by author ID",
		})
		return responses.ServerError(c, err)
	}

	var postResponses []PostResponse = []PostResponse{}

	for _, post := range posts {
		mediaData, err := UnmarshalMediaData(post.MediaData)
		if err != nil {
			mediaData = nil
		}

		postResponses = append(postResponses, PostResponse{
			ID:                post.ID,
			AuthorID:          post.AuthorID,
			AuthorName:        helpers.PGTextToStringOrNil(post.AuthorName),
			AuthorUsername:    helpers.PGTextToStringOrNil(post.AuthorUsername),
			AuthorImageUrl:    helpers.PGTextToStringOrNil(post.AuthorImageUrl),
			AuthorProfileType: post.AuthorProfileType,
			Content:           helpers.PGTextToStringOrNil(post.Content),
			MediaData:         mediaData,
			LocationCode:      post.LocationCode,
			Latitude:          post.Latitude,
			Longitude:         post.Longitude,
			LikesCount:        post.LikesCount,
			CommentsCount:     post.CommentsCount,
			ViewsCount:        post.ViewsCount,
			IsPinned:          post.IsPinned,
			IsEdited:          post.IsEdited,
			EditedAt:          helpers.PGTimestamptzToTimeOrNil(post.EditedAt),
			CreatedAt:         post.CreatedAt,
			DeletedAt:         helpers.PGTimestamptzToTimeOrNil(post.DeletedAt),
			IsLiked:           post.IsLiked,
		})
	}

	// Overlay real-time Redis like counts (source of truth) over DB values.
	h.overlayRedisLikeCounts(goCtx, postResponses)

	// Only cache first page
	if isFirstPage {
		if err := h.cacheAuthorPosts(goCtx, authorID, loggedInUserId, paginationParams.Limit, postResponses); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":     err.Error(),
				"message":   "Error caching author posts",
				"author_id": authorID,
			})
			// Don't fail the request on cache error
		}
	}

	return responses.SendPaginatedResponse(c, fiber.StatusOK, postResponses, paginationParams.Page, paginationParams.Limit, paginationParams.MaxPages, "author posts fetched successfully")
}
