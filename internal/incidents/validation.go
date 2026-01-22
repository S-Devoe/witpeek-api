package incidents

import (
	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/validator"
)

func validateRespondToIncidentRequest(v *validator.Validator, req *RespondToIncidentRequest) {
	// Message is optional, no validation needed
}

func validateDeactivateIncidentRequest(v *validator.Validator, req *DeactivateIncidentRequest) {
	// Reason is optional, no validation needed
}

func validateUpdateResponderStatusRequest(v *validator.Validator, req *UpdateResponderStatusRequest) {
	v.Check(req.Status != "", "status is required")
	v.Check(req.Status == "active" || req.Status == "completed" || req.Status == "cancelled", "status must be 'active', 'completed', or 'cancelled'")
}

func validateIncidentIDParam(v *validator.Validator, c *fiber.Ctx) {
	incidentID := c.Params("incidentId")
	v.Check(incidentID != "", "incident ID is required")
}

func validateIncidentResponseIDParam(v *validator.Validator, c *fiber.Ctx) {
	incidentResponseID := c.Params("incidentResponseId")
	v.Check(incidentResponseID != "", "incident response ID is required")
}

func validateSourceParams(v *validator.Validator, c *fiber.Ctx) {
	sourceType := c.Params("sourceType")
	sourceID := c.Params("sourceId")
	v.Check(sourceType != "", "source type is required")
	v.Check(sourceType == "post" || sourceType == "livestream", "source type must be 'post' or 'livestream'")
	v.Check(sourceID != "", "source ID is required")
}
