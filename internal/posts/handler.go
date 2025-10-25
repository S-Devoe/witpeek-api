package posts

import (
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/notifications"
)

type PostHandler struct {
	Deps                 *deps.Dependencies
	NotificationEnqueuer *notifications.NotificationEnqueuer
}

func NewHandler(deps *deps.Dependencies) *PostHandler {
	return &PostHandler{
		Deps:                 deps,
		NotificationEnqueuer: notifications.NewNotificationEnqueuer(deps),
	}
}
