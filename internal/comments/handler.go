package comments

import (
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/notifications"
)

type CommentHandler struct {
	Deps                 *deps.Dependencies
	NotificationEnqueuer *notifications.NotificationEnqueuer
}

func NewHandler(deps *deps.Dependencies) *CommentHandler {
	return &CommentHandler{
		Deps:                 deps,
		NotificationEnqueuer: notifications.NewNotificationEnqueuer(deps),
	}
}
