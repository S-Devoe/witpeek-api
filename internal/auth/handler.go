package auth

import (
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/notifications"
)

type Handler struct {
	Deps                *deps.Dependencies
	NotificationHandler *notifications.NotificationHandler
}

func NewHandler(deps *deps.Dependencies) *Handler {

	return &Handler{
		Deps:                deps,
		NotificationHandler: notifications.NewNotificationHandler(deps),
	}
}
