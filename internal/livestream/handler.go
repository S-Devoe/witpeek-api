package livestream

import (
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/notifications"
)

type Handler struct {
	Deps                 *deps.Dependencies
	NotificationEnqueuer *notifications.NotificationEnqueuer
}

func NewHandler(deps *deps.Dependencies) *Handler {
	return &Handler{
		Deps:                 deps,
		NotificationEnqueuer: notifications.NewNotificationEnqueuer(deps),
	}
}
