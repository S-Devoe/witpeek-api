package users

import (
	"context"
	"fmt"
	"strings"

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
)

// @Accept json
// @Summary Update logged-in user's profile
// @Description Updates the profile of the currently logged-in user. All fields are optional.
// @Description Email changes are verified: sending a different email does NOT change it yet. A 4-digit code is
// @Description emailed to the new address and the response's pendingEmail is set; the current email stays until
// @Description POST /users/me/email/verify confirms the code (valid 15 minutes). Other fields in the same request are
// @Description applied immediately.
// @Tags users
// @Produce json
// @Param body body UpdateUserRequest true "User details for profile update"
// @Success 200 {object} responses.Envelope{data=users.UserResponseWithLocation} "User profile updated successfully (pendingEmail set if an email change is waiting for verification)"
// @Failure 409 {object} responses.ErrorResponse "Username or email already in use"
// @Failure 422 {object} responses.ErrorResponse "Validation failed"
// @Failure 429 {object} responses.ErrorResponse "A verification code was requested less than a minute ago"
// @Security BearerAuth
// @Router /users/me [patch]
func (h *Handler) UpdateUserHandler(ctx fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	var req UpdateUserRequest

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validateUpdateUserRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	found_user, err := GetUserByIdOrEmailHelper(h.Deps.Store, accessTokenPayload.Sub, nil)
	if err != nil {
		if strings.HasPrefix(err.Error(), UserNotFoundConst) {
			return responses.NotFound(ctx, "user not found")
		}
		return responses.ServerError(ctx, err)
	}

	if req.Username != nil && *req.Username != "" && (found_user.Username == nil || *req.Username != *found_user.Username) {
		usernameTaken, err := h.Deps.Store.UserNameTaken(context.Background(), pgtype.Text{String: *req.Username, Valid: true})
		if err != nil {
			return responses.ServerError(ctx, err)
		}
		if usernameTaken {
			return responses.BadRequest(ctx, fmt.Errorf("username is already taken"))
		}
	}
	// A new email is not applied directly: the user must prove they own it.
	// Send an OTP to the new address and keep the current email until
	// POST /users/me/email/verify confirms it.
	var pendingEmail *string
	if req.Email != nil {
		newEmail := strings.TrimSpace(*req.Email)
		if found_user.Email == nil || !strings.EqualFold(newEmail, *found_user.Email) {
			if ok, err := h.startEmailChange(ctx, found_user.ID, newEmail); !ok {
				return err
			}
			pendingEmail = &newEmail
		}
		req.Email = nil
	}

	var nullProfileType db.NullUserProfileType
	if req.ProfileType != nil {
		nullProfileType = db.NullUserProfileType{
			UserProfileType: *req.ProfileType,
			Valid:           true,
		}
	} else {
		nullProfileType = db.NullUserProfileType{
			Valid: false,
		}
	}

	arg := db.UpdateUserProfileParams{
		ID:          accessTokenPayload.Sub,
		Username:    helpers.StringOrNilToPGText(req.Username),
		ProfileType: nullProfileType,
		FirstName:   helpers.StringOrNilToPGText(req.FirstName),
		LastName:    helpers.StringOrNilToPGText(req.LastName),
		ImageUrl:    helpers.StringOrNilToPGText(req.ImageUrl),
		Email:       helpers.StringOrNilToPGText(req.Email),
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	updatedUser, err := h.Deps.Store.UpdateUserProfile(goCtx, arg)
	if err != nil {
		// The UserNameTaken check above can race with another request; the
		// unique indexes are the real guard.
		if db.ErrorCode(err) == db.UniqueViolation {
			return responses.Conflict(ctx, "username or email is already taken")
		}
		return responses.ServerError(ctx, err)
	}

	// Upsert medical info if provided
	var medicalInfoResp *MedicalInfoResponse
	if req.Medicals != nil {
		medicalID, err := helpers.GenerateULID()
		if err != nil {
			return responses.ServerError(ctx, err)
		}

		allergies := []string{}
		if req.Medicals.Allergies != nil {
			allergies = *req.Medicals.Allergies
		}
		medications := []string{}
		if req.Medicals.Medications != nil {
			medications = *req.Medicals.Medications
		}
		medicalConditions := []string{}
		if req.Medicals.MedicalConditions != nil {
			medicalConditions = *req.Medicals.MedicalConditions
		}

		medArg := db.UpsertMedicalInfoParams{
			ID:                medicalID.String(),
			UserID:            accessTokenPayload.Sub,
			BloodType:         helpers.StringToPGText(req.Medicals.BloodType),
			Allergies:         allergies,
			Medications:       medications,
			MedicalConditions: medicalConditions,
			EmergencyNotes:    helpers.StringOrNilToPGText(req.Medicals.EmergencyNotes),
			OrganDonor:        pgtype.Bool{Bool: req.Medicals.OrganDonor, Valid: true},
			ClinicName:        helpers.StringOrNilToPGText(req.Medicals.ClinicName),
			ClinicPhone:       helpers.StringOrNilToPGText(req.Medicals.ClinicPhone),
			ShareInfo:         pgtype.Bool{Bool: req.Medicals.ShareInfo, Valid: true},
		}

		medicalInfo, err := h.Deps.Store.UpsertMedicalInfo(goCtx, medArg)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "Error upserting medical info",
			})
			return responses.ServerError(ctx, err)
		}
		medicalInfoResp = ToMedicalInfoResponse(medicalInfo)
	} else {
		// Fetch existing medical info to include in response
		medicalInfo, err := h.Deps.Store.GetMedicalInfoByUserID(goCtx, accessTokenPayload.Sub)
		if err == nil {
			medicalInfoResp = ToMedicalInfoResponse(medicalInfo)
		}
	}

	// Invalidate all viewer-specific profile caches for this user
	if h.Deps.RedisClient != nil {
		// Delete the old simple profile key
		profileCacheKey := redisx.UserProfileKey(updatedUser.ID)
		h.Deps.RedisClient.Client.Del(goCtx, profileCacheKey)

		// Delete all viewer-specific profile caches (one DEL per SCAN page)
		redisx.InvalidatePatternKeys(goCtx, h.Deps.RedisClient.Client, redisx.UserProfileViewerPattern(updatedUser.ID))
	}

	return responses.OKResponse(ctx, &UserResponseWithLocation{
		ID:                  updatedUser.ID,
		Name:                helpers.PGTextToStringOrNil(updatedUser.Name),
		PhoneNumber:         updatedUser.PhoneNumber,
		CountryDialCode:     updatedUser.CountryDialCode,
		Country:             updatedUser.Country,
		FullPhoneNumber:     updatedUser.FullPhoneNumber,
		ImageUrl:            helpers.PGTextToStringOrNil(updatedUser.ImageUrl),
		Email:               helpers.PGTextToStringOrNil(updatedUser.Email),
		IsAccountVerified:   updatedUser.IsAccountVerified,
		IsSuspended:         updatedUser.IsSuspended,
		LocationEnabled:     updatedUser.LocationEnabled,
		Latitude:            updatedUser.Latitude,
		Longitude:           updatedUser.Longitude,
		FirstName:           helpers.PGTextToStringOrNil(updatedUser.FirstName),
		LastName:            helpers.PGTextToStringOrNil(updatedUser.LastName),
		Username:            helpers.PGTextToStringOrNil(updatedUser.Username),
		ProfileType:         updatedUser.ProfileType,
		ResponseCount:       updatedUser.ResponseCount,
		TrustedContactCount: updatedUser.TrustedContactCount,
		PostCount:           updatedUser.PostCount,
		LikesCount:          updatedUser.LikesCount,
		CreatedAt:           updatedUser.CreatedAt,
		UpdatedAt:           updatedUser.UpdatedAt,
		MedicalInfo:         medicalInfoResp,
		PendingEmail:        pendingEmail,
	})
}

// @Accept json
// @Summary Update logged-in user's location
// @Description Updates the location of the currently logged-in user
// @Tags users
// @Produce json
// @Param body body UpdateUserLocationRequest true "User location details"
// @Success 200 {object} UpdateUserLocationResponse "User location updated successfully"
// @Security BearerAuth
// @Router /users/location [patch]
func (h *Handler) UpdateUserLocationHandler(ctx fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	var req UpdateUserLocationRequest

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validateUpdateUserLocationRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	_, err := GetUserByIdOrEmailHelper(h.Deps.Store, accessTokenPayload.Sub, nil)
	if err != nil {
		if err.Error() == UserNotFoundConst {
			return responses.NotFound(ctx, "user not found")
		}
		return responses.ServerError(ctx, err)
	}

	// Derive the viewer's country/state (e.g. US, US-TX) from the coordinates
	// and store them alongside the point. The posts feed reads these codes so
	// the client only needs to send a feed tag (no coordinates) when fetching.
	var countryCode, stateCode string
	if h.Deps.Geocoder != nil {
		if loc, geoErr := h.Deps.Geocoder.ReverseGeocode(req.Latitude, req.Longitude); geoErr == nil {
			countryCode = loc.CountryCode
			stateCode = loc.StateCode
		}
	}

	arg := db.UpdateUserLocationParams{
		ID:          accessTokenPayload.Sub,
		Latitude:    req.Latitude,
		Longitude:   req.Longitude,
		CountryCode: countryCode,
		StateCode:   stateCode,
	}
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	if err := h.Deps.Store.UpdateUserLocation(goCtx, arg); err != nil {
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, UpdateUserLocationResponse{
		Message: "user location updated successfully",
	})
}

type ToggleUserLocationResponse struct {
	Message string `json:"message" example:"Location sharing toggled successfully"`
}

// @Summary Toggle user location sharing
// @Description Toggles the location sharing setting for the currently logged-in user
// @Tags users
// @Produce json
// @Success 200 {object} ToggleUserLocationResponse "Location sharing toggled successfully"
// @Security BearerAuth
// @Router /users/location/toggle [patch]
func (h *Handler) ToggleUserLocationSharingHandler(ctx fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	_, err := GetUserByIdOrEmailHelper(h.Deps.Store, accessTokenPayload.Sub, nil)
	if err != nil {
		if strings.HasPrefix(err.Error(), UserNotFoundConst) {
			return responses.NotFound(ctx, "user not found")
		}
		return responses.ServerError(ctx, err)
	}

	if err := h.Deps.Store.ToggleUserLocationEnabled(goCtx, accessTokenPayload.Sub); err != nil {
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, ToggleUserLocationResponse{
		Message: "location sharing toggled successfully",
	})
}
