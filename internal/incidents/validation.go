package incidents

import (
	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/validator"
)

func validateIncidentIDParam(v *validator.Validator, c fiber.Ctx) {
	incidentID := c.Params("incidentId")
	v.Check(incidentID != "", "incident ID is required")
}

func validateIncidentResponseIDParam(v *validator.Validator, c fiber.Ctx) {
	incidentResponseID := c.Params("incidentResponseId")
	v.Check(incidentResponseID != "", "incident response ID is required")
}

func validateSourceParams(v *validator.Validator, c fiber.Ctx) {
	sourceType := c.Params("sourceType")
	sourceID := c.Params("sourceId")
	v.Check(sourceType != "", "source type is required")
	v.Check(sourceType == "post" || sourceType == "livestream", "source type must be 'post' or 'livestream'")
	v.Check(sourceID != "", "source ID is required")
}
