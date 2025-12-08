package comments

import (
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/notifications"
	"github.com/witpeek/internal/posts"
)

type CommentHandler struct {
	Deps                 *deps.Dependencies
	NotificationEnqueuer *notifications.NotificationEnqueuer
	PostCacheInvalidator *posts.PostCacheInvalidator
}

func NewHandler(deps *deps.Dependencies) *CommentHandler {
	var cacheInvalidator *posts.PostCacheInvalidator
	if deps.RedisClient != nil {
		cacheInvalidator = posts.NewPostCacheInvalidator(deps.RedisClient.Client)
	}

	return &CommentHandler{
		Deps:                 deps,
		NotificationEnqueuer: notifications.NewNotificationEnqueuer(deps),
		PostCacheInvalidator: cacheInvalidator,
	}
}
