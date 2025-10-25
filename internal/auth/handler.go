package auth

import (
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/fcm"
	"github.com/witpeek/internal/notifications"
)

type Handler struct {
	Deps                *deps.Dependencies
	NotificationService *notifications.NotificationService
}

func NewHandler(deps *deps.Dependencies) *Handler {
	fcmService, _ := fcm.NewFCMService(deps.Config)
	return &Handler{
		Deps:                deps,
		NotificationService: notifications.NewNotificationService(deps, fcmService),
	}
}
