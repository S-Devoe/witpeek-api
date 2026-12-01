package incidents

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
	"github.com/witpeek/internal/users"
)

// @Accept json
// @Summary Get incident details by source
// @Description Gets incident response settings for a specific post or livestream
// @Tags incidents
// @Produce json
// @Param sourceType path string true "Source type (post or livestream)"
// @Param sourceId path string true "Source ID (post ID or livestream ID)"
// @Success 200 {object} IncidentResponse "Incident details"
// @Security BearerAuth
// @Router /incidents/{sourceType}/{sourceId} [get]
func (h *Handler) GetIncidentBySourceHandler(c fiber.Ctx) error {
	sourceType := c.Params("sourceType")
	sourceID := c.Params("sourceId")

	v := validator.New()
	validateSourceParams(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	incidentExists, err := h.Deps.Store.IncidentExists(goCtx, db.IncidentExistsParams{
		SourceType: db.IncidentSourceType(sourceType),
		SourceID:   sourceID,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error checking incident existence",
		})
		return responses.ServerError(c, err)
	}

	if !incidentExists {
		incident := db.IncidentResponseSetting{
			ID:               "",
			SourceType:       db.IncidentSourceType(sourceType),
			SourceID:         "",
			AuthorID:         "",
			IsResponseActive: false,
			DeactivatedAt:    pgtype.Timestamptz{Valid: false},
			CreatedAt:        time.Now(),
			UpdatedAt:        time.Now(),
		}

		return responses.OKResponse(c, ToIncidentResponse(incident, false, 0, 0, nil))
	}

	result, err := h.Deps.Store.GetIncidentBySourceWithResponderCount(goCtx, db.GetIncidentBySourceWithResponderCountParams{
		SourceType: db.IncidentSourceType(sourceType),
		SourceID:   sourceID,
	})
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Incident not found")
		}
		return responses.ServerError(c, err)
	}

	incident := db.IncidentResponseSetting{
		ID:                 result.ID,
		SourceType:         result.SourceType,
		SourceID:           result.SourceID,
		AuthorID:           result.AuthorID,
		IsResponseActive:   result.IsResponseActive,
		DeactivatedAt:      result.DeactivatedAt,
		DeactivationReason: result.DeactivationReason,
		CreatedAt:          result.CreatedAt,
		UpdatedAt:          result.UpdatedAt,
	}

	// Fetch medical info if the author has opted to share it
	var medicalInfoResp *users.MedicalInfoResponse
	medicalInfo, err := h.Deps.Store.GetMedicalInfoByUserID(goCtx, result.AuthorID)
	if err == nil && medicalInfo.ShareInfo.Valid && medicalInfo.ShareInfo.Bool {
		medicalInfoResp = users.ToMedicalInfoResponse(medicalInfo)
	}

	return responses.OKResponse(c, ToIncidentResponse(incident, true, result.ResponderCount, result.ActiveResponderCount, medicalInfoResp))
}

// @Accept json
// @Summary Respond to an incident
// @Description Allows a user to respond to a security incident
// @Tags incidents
// @Produce json
// @Param incidentId path string true "Incident ID"
// @Param body body RespondToIncidentRequest true "Response details"
// @Success 201 {object} ResponderResponse "Response created"
// @Security BearerAuth
// @Router /incidents/{incidentId}/respond [post]
func (h *Handler) RespondToIncidentHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	incidentID := c.Params("incidentId")

	v := validator.New()
	validateIncidentIDParam(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	var req RespondToIncidentRequest
	if err := validations.ReadJSON(c, &req); err != nil {
		return responses.BadRequest(c, err)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Check if incident exists and is active
	incident, err := h.Deps.Store.GetIncidentResponseSettingsById(goCtx, incidentID)
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Incident not found")
		}
		return responses.ServerError(c, err)
	}

	if !incident.IsResponseActive {
		return responses.BadRequest(c, fmt.Errorf("responses are no longer active for this incident"))
	}

	// Check if user already responded
	hasResponded, err := h.Deps.Store.HasUserRespondedToIncident(goCtx, db.HasUserRespondedToIncidentParams{
		IncidentID:  incidentID,
		ResponderID: userID,
	})
	if err != nil {
		return responses.ServerError(c, err)
	}
	if hasResponded {
		return responses.BadRequest(c, fmt.Errorf("you have already responded to this incident"))
	}

	id, _ := helpers.GenerateULID()

	var message pgtype.Text
	if req.Message != nil {
		message = pgtype.Text{String: *req.Message, Valid: true}
	}

	responder, err := h.Deps.Store.CreateIncidentResponder(goCtx, db.CreateIncidentResponderParams{
		ID:              id.String(),
		IncidentID:      incidentID,
		ResponderID:     userID,
		ResponseMessage: message,
	})
	if err != nil {
		// A concurrent request already responded (UNIQUE(incident_id, responder_id)).
		if db.ErrorCode(err) == db.UniqueViolation {
			return responses.BadRequest(c, fmt.Errorf("you have already responded to this incident"))
		}
		return responses.ServerError(c, err)
	}

	bgCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()
	// Increment the responder's response count
	if err := h.Deps.Store.IncrementUserResponseCount(bgCtx, userID); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "increment_response_count",
			"user_id": userID,
		})
	}

	// Invalidate user profile cache
	if h.Deps.RedisClient != nil {
		redisx.InvalidatePatternKeys(goCtx, h.Deps.RedisClient.Client, redisx.UserProfileKeyPrefix+userID+"*")
	}

	return responses.CreatedResponse(c, &ResponderResponse{
		ID:          responder.ID,
		IncidentID:  responder.IncidentID,
		ResponderID: responder.ResponderID,
		Status:      string(responder.Status),
		RespondedAt: responder.RespondedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}

// @Accept json
// @Summary Get incident responders
// @Description Gets list of users who responded to an incident
// @Tags incidents
// @Produce json
// @Param incidentId path string true "Incident ID"
// @Param page query int false "Page number"
// @Param limit query int false "Items per page"
// @Success 200 {array} ResponderResponse "List of responders"
// @Security BearerAuth
// @Router /incidents/{incidentId}/responders [get]
func (h *Handler) GetIncidentRespondersHandler(c fiber.Ctx) error {
	incidentID := c.Params("incidentId")

	v := validator.New()
	validateIncidentIDParam(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Get total count
	count, err := h.Deps.Store.GetIncidentRespondersCount(goCtx, incidentID)
	if err != nil {
		return responses.ServerError(c, err)
	}

	paginationParams, err := helpers.GetPaginationParamsWithCap(c, int(count))
	if err != nil {
		return responses.BadRequest(c, err)
	}

	responders, err := h.Deps.Store.GetIncidentResponders(goCtx, db.GetIncidentRespondersParams{
		IncidentID: incidentID,
		Limit:      paginationParams.Limit,
		Offset:     paginationParams.Offset,
	})
	if err != nil {
		return responses.ServerError(c, err)
	}

	responderResponses := make([]*ResponderResponse, len(responders))
	for i, r := range responders {
		responderResponses[i] = ToResponderResponse(r)
	}

	return responses.SendPaginatedResponse(c, fiber.StatusOK, responderResponses, paginationParams.Page, paginationParams.Limit, paginationParams.MaxPages, "Responders fetched successfully")
}

// @Accept json
// @Summary Deactivate incident responses
// @Description Author can deactivate responses for their incident (no more responses allowed)
// @Tags incidents
// @Produce json
// @Param incidentId path string true "Incident ID"
// @Param body body DeactivateIncidentRequest true "Deactivation reason"
// @Success 200 {object} IncidentResponse "Incident deactivated"
// @Security BearerAuth
// @Router /incidents/{incidentId}/deactivate [post]
func (h *Handler) DeactivateIncidentHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	incidentID := c.Params("incidentId")

	v := validator.New()
	validateIncidentIDParam(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	var req DeactivateIncidentRequest
	if err := validations.ReadJSON(c, &req); err != nil {
		return responses.BadRequest(c, err)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Check author before DB update
	incident, err := h.Deps.Store.GetIncidentResponseSettingsById(goCtx, incidentID)
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Incident not found")
		}
		return responses.ServerError(c, err)
	}
	isAuthor, err := h.verifySourceAuthor(goCtx, string(incident.SourceType), incident.SourceID, userID)
	if err != nil {
		return responses.ServerError(c, err)
	}
	if !isAuthor {
		return responses.ForbiddenRequest(c, "Only the author can deactivate this incident")
	}

	var reason pgtype.Text
	if req.Reason != nil {
		reason = pgtype.Text{String: *req.Reason, Valid: true}
	}

	incident, err = h.Deps.Store.DeactivateIncidentResponse(goCtx, db.DeactivateIncidentResponseParams{
		ID:                 incidentID,
		DeactivationReason: reason,
		AuthorID:           userID,
	})
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Incident not found or you are not the author")
		}
		return responses.ServerError(c, err)
	}

	// Get responder counts
	result, _ := h.Deps.Store.GetIncidentWithResponderCount(goCtx, incidentID)

	return responses.OKResponse(c, ToIncidentResponse(incident, true, result.ResponderCount, result.ActiveResponderCount, nil))
}

// @Accept json
// @Summary Reactivate incident responses
// @Description Author can reactivate responses for their incident
// @Tags incidents
// @Produce json
// @Param incidentId path string true "Incident ID"
// @Success 200 {object} IncidentResponse "Incident reactivated"
// @Security BearerAuth
// @Router /incidents/{incidentId}/reactivate [post]
func (h *Handler) ReactivateIncidentHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	incidentID := c.Params("incidentId")

	v := validator.New()
	validateIncidentIDParam(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Check author before DB update
	incident, err := h.Deps.Store.GetIncidentResponseSettingsById(goCtx, incidentID)
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Incident not found")
		}
		return responses.ServerError(c, err)
	}
	isAuthor, err := h.verifySourceAuthor(goCtx, string(incident.SourceType), incident.SourceID, userID)
	if err != nil {
		return responses.ServerError(c, err)
	}
	if !isAuthor {
		return responses.ForbiddenRequest(c, "Only the author can reactivate this incident")
	}

	incident, err = h.Deps.Store.ReactivateIncidentResponse(goCtx, db.ReactivateIncidentResponseParams{
		ID:       incidentID,
		AuthorID: userID,
	})
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Incident not found or you are not the author")
		}
		return responses.ServerError(c, err)
	}

	// Get responder counts
	result, _ := h.Deps.Store.GetIncidentWithResponderCount(goCtx, incidentID)

	return responses.OKResponse(c, ToIncidentResponse(incident, true, result.ResponderCount, result.ActiveResponderCount, nil))
}

// @Accept json
// @Summary Cancel your response to an incident
// @Description Responder can cancel their own response
// @Tags incidents
// @Produce json
// @Param incidentResponseId path string true "Incident Response ID"
// @Success 200 {object} MessageResponse "Response cancelled"
// @Security BearerAuth
// @Router /incidents/responders/{incidentResponseId}/cancel [post]
func (h *Handler) CancelResponseHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	incidentResponseID := c.Params("incidentResponseId")

	v := validator.New()
	validateIncidentResponseIDParam(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	_, err := h.Deps.Store.CancelResponderByUser(goCtx, db.CancelResponderByUserParams{
		ID:          incidentResponseID,
		ResponderID: userID,
	})
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Response not found or you are not the responder")
		}
		return responses.ServerError(c, err)
	}

	return responses.OKResponse(c, &MessageResponse{Message: "Response cancelled successfully"})
}

// @Accept json
// @Summary Mark your response as completed
// @Description Responder can mark their response as completed
// @Tags incidents
// @Produce json
// @Param incidentResponseId path string true "Incident Response record ID"
// @Success 200 {object} MessageResponse "Response completed"
// @Security BearerAuth
// @Router /incidents/responders/{incidentResponseId}/complete [post]
func (h *Handler) CompleteResponseHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	incidentResponseID := c.Params("incidentResponseId")

	v := validator.New()
	validateIncidentResponseIDParam(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	_, err := h.Deps.Store.CompleteResponderByUser(goCtx, db.CompleteResponderByUserParams{
		ID:          incidentResponseID,
		ResponderID: userID,
	})
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Response not found or you are not the responder")
		}
		return responses.ServerError(c, err)
	}

	return responses.OKResponse(c, &MessageResponse{Message: "Response marked as completed"})
}

// @Accept json
// @Summary Get my incident responses
// @Description Get all incidents the current user has responded to
// @Tags incidents
// @Produce json
// @Param page query int false "Page number"
// @Param limit query int false "Items per page"
// @Success 200 {array} ResponderResponse "List of user's responses"
// @Security BearerAuth
// @Router /incidents/my-responses [get]
func (h *Handler) GetMyResponsesHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// For pagination, we'll use default values
	page := fiber.Query[int](c, "page", 1)
	limit := fiber.Query[int](c, "limit", 20)
	offset := (page - 1) * limit

	responsesList, err := h.Deps.Store.GetUserIncidentResponses(goCtx, db.GetUserIncidentResponsesParams{
		ResponderID: userID,
		Limit:       int32(limit),
		Offset:      int32(offset),
	})
	if err != nil {
		return responses.ServerError(c, err)
	}

	return responses.OKResponse(c, responsesList)
}

// Helper to verify if user is the author of the source
func (h *Handler) verifySourceAuthor(ctx context.Context, sourceType, sourceID, userID string) (bool, error) {
	switch sourceType {
	case "post":
		post, err := h.Deps.Store.GetPostByID(ctx, db.GetPostByIDParams{ID: sourceID})
		if err != nil {
			return false, err
		}
		return post.AuthorID == userID, nil
	case "livestream":
		stream, err := h.Deps.Store.GetLiveStreamByID(ctx, sourceID)
		if err != nil {
			return false, err
		}
		return stream.HostID == userID, nil
	default:
		return false, fmt.Errorf("invalid source type")
	}
}
