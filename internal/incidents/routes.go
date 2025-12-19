package incidents

import (
	"github.com/gofiber/fiber/v2"
)

func RegisterRoutes(router fiber.Router, h *Handler) {
	incidents := router.Group("/incidents")

	incidents.Get("/:sourceType/:sourceId", h.GetIncidentBySourceHandler)
	incidents.Post("/:incidentId/respond", h.RespondToIncidentHandler)
	incidents.Get("/:incidentId/responders", h.GetIncidentRespondersHandler)
	incidents.Post("/:incidentId/deactivate", h.DeactivateIncidentHandler)
	incidents.Post("/:incidentId/reactivate", h.ReactivateIncidentHandler)
	incidents.Post("/responders/:responderId/cancel", h.CancelResponseHandler)
	incidents.Post("/responders/:responderId/complete", h.CompleteResponseHandler)
	// incidents.Get("/my-responses", h.GetMyResponsesHandler)
}
