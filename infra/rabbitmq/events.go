package rabbitmq

import (
	"context"
	"time"
)

// PostEvent represents an event for a post action
type PostEvent struct {
	Type      string `json:"type"`
	PostID    string `json:"post_id"`
	UserID    string `json:"user_id"`
	Action    string `json:"action,omitempty"`
	Delta     int    `json:"delta,omitempty"`
	Timestamp int64  `json:"timestamp"`
}

// CommentEvent represents an event for a comment action
type CommentEvent struct {
	Type      string `json:"type"`
	CommentID string `json:"comment_id"`
	PostID    string `json:"post_id"`
	UserID    string `json:"user_id"`
	Action    string `json:"action,omitempty"`
	Delta     int    `json:"delta,omitempty"`
	Content   string `json:"content,omitempty"`
	Timestamp int64  `json:"timestamp"`
}

// NotificationEvent represents a notification event
type NotificationEvent struct {
	Type             string                 `json:"type"`
	NotificationType string                 `json:"notification_type"`
	RecipientID      string                 `json:"recipient_id,omitempty"`
	UserIDs          []string               `json:"user_ids,omitempty"`
	Title            string                 `json:"title,omitempty"`
	Body             string                 `json:"body,omitempty"`
	ReferenceID      string                 `json:"reference_id,omitempty"`
	Data             map[string]string      `json:"data,omitempty"`
	CustomData       map[string]interface{} `json:"custom_data,omitempty"`
	Timestamp        int64                  `json:"timestamp"`
}

// PublishPostEvent publishes a post event to the posts queue
func (r *RabbitMQClient) PublishPostEvent(ctx context.Context, event *PostEvent) error {
	if event.Timestamp == 0 {
		event.Timestamp = time.Now().UnixMilli()
	}

	data := map[string]interface{}{
		"type":      event.Type,
		"post_id":   event.PostID,
		"entity_id": event.PostID,
		"user_id":   event.UserID,
		"action":    event.Action,
		"delta":     event.Delta,
		"timestamp": event.Timestamp,
	}

	return r.PublishRaw(ctx, QueueNamePosts, data)
}

// PublishCommentEvent publishes a comment event to the comments queue
func (r *RabbitMQClient) PublishCommentEvent(ctx context.Context, event *CommentEvent) error {
	if event.Timestamp == 0 {
		event.Timestamp = time.Now().UnixMilli()
	}

	data := map[string]interface{}{
		"type":       event.Type,
		"comment_id": event.CommentID,
		"entity_id":  event.CommentID,
		"post_id":    event.PostID,
		"user_id":    event.UserID,
		"action":     event.Action,
		"delta":      event.Delta,
		"content":    event.Content,
		"timestamp":  event.Timestamp,
	}

	return r.PublishRaw(ctx, QueueNameComments, data)
}

// PublishNotificationEvent publishes a notification event to the notifications queue
func (r *RabbitMQClient) PublishNotificationEvent(ctx context.Context, event *NotificationEvent) error {
	if event.Timestamp == 0 {
		event.Timestamp = time.Now().UnixMilli()
	}

	data := map[string]interface{}{
		"type":              event.Type,
		"notification_type": event.NotificationType,
		"recipient_id":      event.RecipientID,
		"user_ids":          event.UserIDs,
		"title":             event.Title,
		"body":              event.Body,
		"reference_id":      event.ReferenceID,
		"data":              event.Data,
		"custom_data":       event.CustomData,
		"timestamp":         event.Timestamp,
	}

	return r.PublishRaw(ctx, QueueNameNotifications, data)
}

// PublishUserEvent publishes a user event to the users queue
func (r *RabbitMQClient) PublishUserEvent(ctx context.Context, eventType, userID string, data map[string]interface{}) error {
	if data == nil {
		data = make(map[string]interface{})
	}
	data["type"] = eventType
	data["user_id"] = userID
	data["entity_id"] = userID
	data["timestamp"] = time.Now().UnixMilli()

	return r.PublishRaw(ctx, QueueNameUsers, data)
}

// PublishGeneralEvent publishes a general event to the general queue
func (r *RabbitMQClient) PublishGeneralEvent(ctx context.Context, eventType string, data map[string]interface{}) error {
	if data == nil {
		data = make(map[string]interface{})
	}
	data["type"] = eventType
	data["timestamp"] = time.Now().UnixMilli()

	return r.PublishRaw(ctx, QueueNameGeneral, data)
}
