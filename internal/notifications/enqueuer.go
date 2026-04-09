package notifications

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/witpeek/helpers"
	"github.com/witpeek/infra/rabbitmq"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
)

const (
	// job type
	NotificationJobTypePush = "notification_push"
	// notif type
	NotificationTypeLiveStream = "livestream"
)

// NotificationEnqueuer handles enqueuing notification jobs to RabbitMQ
type NotificationEnqueuer struct {
	deps           *deps.Dependencies
	rabbitMQClient *rabbitmq.RabbitMQClient
}

// NotificationJob represents a notification job
type NotificationJob struct {
	Type    string                 `json:"type"`
	Payload map[string]interface{} `json:"payload"`
}

// NewNotificationEnqueuer creates a new notification enqueuer
func NewNotificationEnqueuer(deps *deps.Dependencies) *NotificationEnqueuer {
	return &NotificationEnqueuer{
		deps:           deps,
		rabbitMQClient: deps.RabbitMQClient,
	}
}

// EnqueueChatNotification enqueues a chat notification job
func (ne *NotificationEnqueuer) EnqueueChatNotification(ctx context.Context, recipientID, senderName, senderID, message, chatID string) error {
	job := &NotificationJob{
		Type: NotificationJobTypePush,
		Payload: map[string]any{
			"notification_type": db.NotificationTypeChat,
			"recipient_id":      recipientID,
			"sender_name":       senderName,
			"sender_id":         senderID,
			"message":           message,
			"chat_id":           chatID,
		},
	}
	return ne.enqueueJob(ctx, job)
}

// EnqueuePostNotification enqueues a post notification job
func (ne *NotificationEnqueuer) EnqueuePostNotification(ctx context.Context, postID, authorID, authorName string, latitude, longitude float64) error {
	job := &NotificationJob{
		Type: NotificationJobTypePush,
		Payload: map[string]interface{}{
			"notification_type": db.NotificationTypePost,
			"post_id":           postID,
			"author_id":         authorID,
			"author_name":       authorName,
			"latitude":          latitude,
			"longitude":         longitude,
		},
	}
	return ne.enqueueJob(ctx, job)
}

// EnqueueLiveStreamNotification enqueues a live stream notification job
func (ne *NotificationEnqueuer) EnqueueLiveStreamNotification(ctx context.Context, streamID, hostID, hostName, title string, latitude, longitude float64, alertType string, alertRadius float64) error {
	job := &NotificationJob{
		Type: NotificationJobTypePush,
		Payload: map[string]any{
			"stream_id":         streamID,
			"host_id":           hostID,
			"host_name":         hostName,
			"title":             title,
			"latitude":          latitude,
			"longitude":         longitude,
			"notification_type": NotificationTypeLiveStream,
			"alert_type":        alertType,
			"alert_radius":      alertRadius,
		},
	}
	return ne.enqueueJob(ctx, job)
}

// EnqueueGenericNotification enqueues a generic notification job
func (ne *NotificationEnqueuer) EnqueueGenericNotification(ctx context.Context, userIDs []string, title, body, notificationType, referenceID string, data map[string]string, customData map[string]interface{}) error {
	job := &NotificationJob{
		Type: NotificationJobTypePush,
		Payload: map[string]any{
			"notification_type": notificationType,
			"user_ids":          userIDs,
			"title":             title,
			"body":              body,
			"reference_id":      referenceID,
			"data":              data,
			"custom_data":       customData,
		},
	}
	return ne.enqueueJob(ctx, job)
}

// EnqueueSingleUserNotification enqueues a single user notification job
func (ne *NotificationEnqueuer) EnqueueSingleUserNotification(ctx context.Context, recipientID, title, body, notificationType, referenceID string, data map[string]string, customData map[string]interface{}) error {
	job := &NotificationJob{
		Type: NotificationJobTypePush,
		Payload: map[string]interface{}{
			"notification_type": notificationType,
			"recipient_id":      recipientID,
			"title":             title,
			"body":              body,
			"reference_id":      referenceID,
			"data":              data,
			"custom_data":       customData,
		},
	}
	return ne.enqueueJob(ctx, job)
}

// enqueueJob enqueues a job to RabbitMQ
func (ne *NotificationEnqueuer) enqueueJob(ctx context.Context, job *NotificationJob) error {
	if ne.rabbitMQClient == nil {
		return fmt.Errorf("RabbitMQ client is not initialized")
	}

	jobID, err := helpers.GenerateULID()
	if err != nil {
		return fmt.Errorf("failed to generate job ID: %w", err)
	}

	payloadJSON, err := json.Marshal(job.Payload)
	if err != nil {
		return fmt.Errorf("failed to serialize job payload: %w", err)
	}

	fields := map[string]any{
		"id":   jobID.String(),
		"type": job.Type,
	}

	var payloadMap map[string]any
	if err := json.Unmarshal(payloadJSON, &payloadMap); err != nil {
		return fmt.Errorf("failed to unmarshal payload for merge: %w", err)
	}

	for k, v := range payloadMap {
		fields[k] = v
	}

	// Publish to RabbitMQ
	err = ne.rabbitMQClient.PublishRaw(ctx, rabbitmq.QueueNameNotifications, fields)
	if err != nil {
		return fmt.Errorf("failed to publish to RabbitMQ: %w", err)
	}

	ne.deps.Logger.PrintInfo("Notification job enqueued to RabbitMQ", map[string]string{
		"job_id":   jobID.String(),
		"job_type": job.Type,
		"queue":    rabbitmq.QueueNameNotifications,
	})

	return nil
}

// EnqueueFollowNotification enqueues a follow notification
func (ne *NotificationEnqueuer) EnqueueFollowNotification(ctx context.Context, followedID, followerName, followerID string) error {
	return ne.EnqueueSingleUserNotification(
		ctx,
		followedID,
		"New Follower",
		fmt.Sprintf("%s started following you", followerName),
		"follow",
		"",
		map[string]string{
			"follower_name": followerName,
			"follower_id":   followerID,
			"followed_id":   followedID,
		},
		nil,
	)
}

// EnqueueLikeNotification enqueues a like notification
func (ne *NotificationEnqueuer) EnqueueLikeNotification(ctx context.Context, postAuthorID, likerName, postID string) error {
	return ne.EnqueueSingleUserNotification(
		ctx,
		postAuthorID,
		"Post Liked",
		fmt.Sprintf("%s liked your post", likerName),
		"like",
		postID,
		map[string]string{
			"liker_name": likerName,
			"post_id":    postID,
		},
		nil,
	)
}

// EnqueueCommentNotification enqueues a comment notification
func (ne *NotificationEnqueuer) EnqueueCommentNotification(ctx context.Context, postAuthorID, commenterName, comment, postID string) error {
	return ne.EnqueueSingleUserNotification(
		ctx,
		postAuthorID,
		"New Comment",
		fmt.Sprintf("%s commented on your post: %s", commenterName, comment),
		"comment",
		postID,
		map[string]string{
			"commenter_name": commenterName,
			"post_id":        postID,
			"comment":        comment,
		},
		nil,
	)
}
