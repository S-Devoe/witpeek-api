package posts

import (
	"context"

	"github.com/witpeek/infra/rabbitmq"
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

// enqueuePostCountUpdate publishes a post count update job to the users queue
func (h *PostHandler) enqueuePostCountUpdate(ctx context.Context, userID, action string) {
	if h.Deps.RabbitMQClient == nil {
		return
	}

	fields := map[string]interface{}{
		"type":    "user_post_count_increment",
		"user_id": userID,
		"action":  action,
	}

	if err := h.Deps.RabbitMQClient.PublishRaw(ctx, rabbitmq.QueueNameUsers, fields); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id": userID,
			"action":  action,
			"error":   "failed to enqueue post count update",
		})
	}
}
