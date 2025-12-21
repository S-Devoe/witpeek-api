package follow

import (
	"context"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
	db "github.com/witpeek/internal/db/sqlc"
)

// @Accept json
// @Summary Get followers of a user
// @Description Retrieves a paginated list of followers for a specified user
// @Tags follow
// @Produce json
// @Param id path string true "ID of the user whose followers are to be retrieved"
// @Param cursor query string false "Cursor for pagination"
// @Success 200 {object} UserFollowsResponse "List of followers retrieved successfully"
// @Security BearerAuth
// @Router /followers/{userID} [get]
func (h *Handler) GetUserFollowersHandler(c *fiber.Ctx) error {

	v := validator.New()
	validateGetUserFollowsParams(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}
	userID := c.Params("userID")
	cursor := c.Query("cursor", "")

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	arg := db.GetUserFollowersDetailsByUserIDParams{
		FollowedID: userID,
		Limit:      constants.DefaultPageSize + 1,
		Cursor:     cursor,
	}
	rows, err := h.Deps.Store.GetUserFollowersDetailsByUserID(goCtx, arg)

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error fetching user followers",
		})
		return responses.ServerError(c, err)
	}

	var followerRows []GetUserFollowsDetailsRows = []GetUserFollowsDetailsRows{}

	for _, row := range rows {
		followerRows = append(followerRows, GetUserFollowsDetailsRows{
			UserID:    row.UserID,
			Username:  helpers.PGTextToStringOrNil(row.Username),
			Name:      helpers.PGTextToStringOrNil(row.Name),
			ImageUrl:  helpers.PGTextToStringOrNil(row.ImageUrl),
			CreatedAt: row.CreatedAt,
			ID:        row.Cursor,
		})
	}
	hasMore := false
	nextCursor := ""
	if int32(len(rows)) > int32(constants.DefaultPageSize) {
		hasMore = true
		followerRows = followerRows[:constants.DefaultPageSize]
	}
	if len(rows) > 0 && hasMore {
		nextCursor = followerRows[len(followerRows)-1].ID
	}
	return responses.OKResponse(c, UserFollowsResponse{
		Results:    followerRows,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}

// @Accept json
// @Summary Get users followed by a user
// @Description Retrieves a paginated list of users that a specified user is following
// @Tags follow
// @Produce json
// @Param id path string true "ID of the user whose following list is to be retrieved"
// @Param cursor query string false "Cursor for pagination"
// @Success 200 {object} UserFollowsResponse "List of followed users retrieved successfully"
// @Security BearerAuth
// @Router /following/{userID} [get]
func (h *Handler) GetUserFollowingHandler(c *fiber.Ctx) error {

	v := validator.New()
	validateGetUserFollowsParams(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	userID := c.Params("userID")
	cursor := c.Query("cursor", "")

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	arg := db.GetUserFollowingDetailsByUserIDParams{
		FollowerID: userID,
		Limit:      constants.DefaultPageSize + 1,
		Cursor:     cursor,
	}

	rows, err := h.Deps.Store.GetUserFollowingDetailsByUserID(goCtx, arg)

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error fetching user following",
		})
		return responses.ServerError(c, err)
	}

	var followingRows []GetUserFollowsDetailsRows = []GetUserFollowsDetailsRows{}

	for _, row := range rows {
		followingRows = append(followingRows, GetUserFollowsDetailsRows{
			UserID:    row.UserID,
			Username:  helpers.PGTextToStringOrNil(row.Username),
			Name:      helpers.PGTextToStringOrNil(row.Name),
			ImageUrl:  helpers.PGTextToStringOrNil(row.ImageUrl),
			CreatedAt: row.CreatedAt,
			ID:        row.Cursor,
		})
	}
	hasMore := false
	nextCursor := ""
	if int32(len(rows)) > int32(constants.DefaultPageSize) {
		hasMore = true
		followingRows = followingRows[:constants.DefaultPageSize]
	}
	if len(rows) > 0 && hasMore {
		nextCursor = followingRows[len(followingRows)-1].ID
	}
	return responses.OKResponse(c, UserFollowsResponse{
		Results:    followingRows,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}
