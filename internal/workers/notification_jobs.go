package workers

// NotificationJobCreator provides helper functions to create notification jobs
type NotificationJobCreator struct{}

// CreateChatNotificationJob creates a job for chat notifications
func (njc *NotificationJobCreator) CreateChatNotificationJob(recipientID, senderName, message, chatID string) *Job {
	return &Job{
		Type: JobTypeNotificationPush,
		Payload: map[string]interface{}{
			"notification_type": "chat",
			"recipient_id":      recipientID,
			"sender_name":       senderName,
			"message":           message,
			"chat_id":           chatID,
		},
	}
}

// CreatePostNotificationJob creates a job for post notifications
func (njc *NotificationJobCreator) CreatePostNotificationJob(postID, authorID, authorName string, latitude, longitude float64) *Job {
	return &Job{
		Type: JobTypeNotificationPush,
		Payload: map[string]interface{}{
			"notification_type": "post",
			"post_id":           postID,
			"author_id":         authorID,
			"author_name":       authorName,
			"latitude":          latitude,
			"longitude":         longitude,
		},
	}
}

// CreateLiveStreamNotificationJob creates a job for live stream notifications
func (njc *NotificationJobCreator) CreateLiveStreamNotificationJob(streamID, hostID, hostName, title string, latitude, longitude float64) *Job {
	return &Job{
		Type: JobTypeLiveStreamNotification,
		Payload: map[string]interface{}{
			"stream_id": streamID,
			"host_id":   hostID,
			"host_name": hostName,
			"title":     title,
			"latitude":  latitude,
			"longitude": longitude,
		},
		Priority: PriorityHigh, // High priority for live events
	}
}

// CreateGenericNotificationJob creates a job for generic notifications
func (njc *NotificationJobCreator) CreateGenericNotificationJob(userIDs []string, title, body, notificationType, referenceID string, data map[string]string, customData map[string]interface{}) *Job {
	return &Job{
		Type: JobTypeNotificationPush,
		Payload: map[string]interface{}{
			"notification_type": notificationType,
			"user_ids":          userIDs,
			"title":             title,
			"body":              body,
			"reference_id":      referenceID,
			"data":              data,
			"custom_data":       customData,
		},
	}
}

// CreateSingleUserNotificationJob creates a job for single user notifications
func (njc *NotificationJobCreator) CreateSingleUserNotificationJob(recipientID, title, body, notificationType, referenceID string, data map[string]string, customData map[string]interface{}) *Job {
	return &Job{
		Type: JobTypeNotificationPush,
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
}

// CreateNotificationCleanupJob creates a job for cleaning up old notifications
func (njc *NotificationJobCreator) CreateNotificationCleanupJob(daysOld int) *Job {
	return &Job{
		Type: JobTypeNotificationCleanup,
		Payload: map[string]interface{}{
			"days": daysOld,
		},
		Priority: PriorityLow, // Low priority background task
	}
}

// NewNotificationJobCreator creates a new notification job creator
func NewNotificationJobCreator() *NotificationJobCreator {
	return &NotificationJobCreator{}
}
