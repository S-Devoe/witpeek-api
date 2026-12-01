package users

import "github.com/gofiber/fiber/v3"

func (h *Handler) RegisterRoutes(router fiber.Router) {
	userRouter := router.Group("/users")
	userRouter.Get("/me", h.GetLoggedInUserHandler)
	userRouter.Patch("/me", h.UpdateUserHandler)
	userRouter.Delete("/me", h.DeleteAccountHandler)
	userRouter.Post("/me/email/verify", h.VerifyEmailChangeHandler)
	userRouter.Patch("/location", h.UpdateUserLocationHandler)
	userRouter.Patch("/location/toggle", h.ToggleUserLocationSharingHandler)
	userRouter.Get("/nearby", h.GetUsersNearbyHandler)
	userRouter.Get("/search", h.SearchUsersHandler)
	// Keep the /:id param route last so static routes above take priority.
	userRouter.Get("/:id", h.GetOtherUserProfileHandler)

}
