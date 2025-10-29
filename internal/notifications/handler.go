package notifications

import (
	"github.com/witpeek/internal/deps"
)

type NotificationHandler struct {
	Deps *deps.Dependencies
}

// NewNotificationHandler creates a new notification handler
func NewNotificationHandler(deps *deps.Dependencies) *NotificationHandler {
	return &NotificationHandler{
		Deps: deps,
	}
}
