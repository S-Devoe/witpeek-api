package posts

import (
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/notifications"
)

type PostHandler struct {
	Deps                 *deps.Dependencies
	NotificationEnqueuer *notifications.NotificationEnqueuer
	PostCacheInvalidator *PostCacheInvalidator
}

func NewHandler(deps *deps.Dependencies) *PostHandler {
	var cacheInvalidator *PostCacheInvalidator
	if deps.RedisClient != nil {
		cacheInvalidator = NewPostCacheInvalidator(deps.RedisClient.Client)
	}

	return &PostHandler{
		Deps:                 deps,
		NotificationEnqueuer: notifications.NewNotificationEnqueuer(deps),
		PostCacheInvalidator: cacheInvalidator,
	}
}
