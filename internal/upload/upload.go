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
// @Summary Get a signed Cloudinary upload
// @Description Returns a signature for uploading one file directly to Cloudinary (POST the file to uploadUrl with
// @Description api_key, timestamp, public_id and signature). The server builds public_id under users/<your id>/ from a
// @Description sanitised fileName, so send back the returned publicId unchanged. When the server has
// @Description UPLOAD_RESTRICT_FORMATS enabled, the response also has "params" (e.g. allowed_formats) that must be sent
// @Description to Cloudinary as-is, or the upload is rejected.
// @Tags upload
// @Produce json
// @Param body body UploadRequesParams true "File name and type for upload"
// @Success 200 {object} responses.Envelope{data=cloudinary.SignedUpload} "Signed upload parameters"
// @Failure 401 {object} responses.ErrorResponse "Missing or invalid token"
// @Failure 422 {object} responses.ErrorResponse "fileName/fileType missing or invalid (fileType: image, video, raw)"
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
