package auth

import (
	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/internal/users"
)

func (h *Handler) RegisterRoutes(router fiber.Router) {
	userHandler := users.NewHandler(h.Deps)

	authRouter := router.Group("/auth")
	authRouter.Post("/register-user", userHandler.RegisterUserHandler)
	authRouter.Post("/resend-activation-token", h.ResendActivationTokenHandler)
	authRouter.Post("/verify", h.VerifyUserByEmailHandler)
	authRouter.Post("/request-login-otp", h.RequestLoginOtpHandler)
	authRouter.Post("/verify-login-otp", h.ValidateLoginOtpHandler)
	authRouter.Post("/refresh-token", h.RefreshTokenHandler)

}

func (h *Handler) GuardedAuthRoutes(router fiber.Router) {
	authRouter := router.Group("/auth")
	authRouter.Post("/logout", h.LogoutHandler)
}
