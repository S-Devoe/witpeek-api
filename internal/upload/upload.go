package upload

import (
	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	"github.com/witpeek/infra/cloudinary"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Upload a file
// @Description Uploads a file to the server and returns a signed upload URL
// @Tags upload
// @Produce json
// @Param body body UploadRequesParams true "File name and type for upload"
// @Security BearerAuth
// @Router /upload [post]
func (h *Handler) UploadFile(ctx fiber.Ctx) error {

	var req UploadRequesParams

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}
	v := validator.New()
	validateUploadRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	payload, ok := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	if !ok || payload == nil {
		return responses.AuthRequired(ctx)
	}

	arg := cloudinary.UploadParams{
		OwnerID:         payload.Sub,
		FileName:        req.FileName,
		ResourceType:    req.FileType,
		RestrictFormats: h.Deps.Config.UploadRestrictFormats,
	}

	signedUpload, err := h.Deps.Cloudinary.GenerateSignedUpload(arg)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Failed to generate signed upload URL",
		})
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, signedUpload)
}
