package incidents

import (
	"github.com/gofiber/fiber/v3"
)

func (h *Handler) RegisterRoutes(router fiber.Router) {
	incidents := router.Group("/incidents")

	incidents.Get("/:sourceType/:sourceId", h.GetIncidentBySourceHandler)
	incidents.Post("/:incidentId/respond", h.RespondToIncidentHandler)
	incidents.Get("/:incidentId/responders", h.GetIncidentRespondersHandler)
	incidents.Post("/:incidentId/deactivate", h.DeactivateIncidentHandler)
	incidents.Post("/:incidentId/reactivate", h.ReactivateIncidentHandler)
	incidents.Post("/responders/:incidentResponseId/cancel", h.CancelResponseHandler)
	incidents.Post("/responders/:incidentResponseId/complete", h.CompleteResponseHandler)
	// incidents.Get("/my-responses", h.GetMyResponsesHandler)
}
