package livestream

import (
	"time"

	db "github.com/witpeek/internal/db/sqlc"
)

// DTOs for API requests/responses

type CreateLiveStreamRequest struct {
	Title              string     `json:"title" validate:"required,min=1,max=255"`
	Description        string     `json:"description" validate:"max=2000"`
	ThumbnailURL       string     `json:"thumbnail_url" validate:"omitempty,url"`
	ScheduledStartTime *time.Time `json:"scheduled_start_time"`
	LocationCode       string     `json:"location_code" validate:"required,len=2"`
	Latitude           float64    `json:"latitude" validate:"required,latitude"`
	Longitude          float64    `json:"longitude" validate:"required,longitude"`
	IsPublic           bool       `json:"is_public"`
	AllowComments      bool       `json:"allow_comments"`
	AllowScreenShare   bool       `json:"allow_screen_share"`
	MaxViewers         *int32     `json:"max_viewers" validate:"omitempty,min=1"`
	IsPremium          bool       `json:"is_premium"`
	TicketPrice        *string    `json:"ticket_price" validate:"omitempty,numeric"`
}

type UpdateLiveStreamRequest struct {
	Title            *string `json:"title" validate:"omitempty,min=1,max=255"`
	Description      *string `json:"description" validate:"omitempty,max=2000"`
	ThumbnailURL     *string `json:"thumbnail_url" validate:"omitempty,url"`
	AllowComments    *bool   `json:"allow_comments"`
	AllowScreenShare *bool   `json:"allow_screen_share"`
}

type UpdateStreamStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=scheduled live paused ended cancelled"`
}

type LiveStreamResponse struct {
	ID                 string              `json:"id"`
	HostID             string              `json:"host_id"`
	StreamID           string              `json:"stream_id"`
	RoomID             string              `json:"room_id"`
	Title              string              `json:"title"`
	Description        *string             `json:"description"`
	ThumbnailURL       *string             `json:"thumbnail_url"`
	Status             db.LiveStreamStatus `json:"status"`
	ScheduledStartTime *time.Time          `json:"scheduled_start_time"`
	ActualStartTime    *time.Time          `json:"actual_start_time"`
	EndTime            *time.Time          `json:"end_time"`
	LocationCode       string              `json:"location_code"`
	Latitude           float64             `json:"latitude"`
	Longitude          float64             `json:"longitude"`
	ViewerCount        int32               `json:"viewer_count"`
	TotalViews         int32               `json:"total_views"`
	PeakViewerCount    int32               `json:"peak_viewer_count"`
	LikeCount          int32               `json:"like_count"`
	CommentCount       int32               `json:"comment_count"`
	ShareCount         int32               `json:"share_count"`
	IsPublic           bool                `json:"is_public"`
	AllowComments      bool                `json:"allow_comments"`
	AllowScreenShare   bool                `json:"allow_screen_share"`
	MaxViewers         *int32              `json:"max_viewers"`
	IsPremium          bool                `json:"is_premium"`
	TicketPrice        *string             `json:"ticket_price"`
	Host               *LiveStreamHostInfo `json:"host,omitempty"`
	StreamCredentials  *StreamCredentials  `json:"stream_credentials,omitempty"` // GetStream authentication
	CreatedAt          time.Time           `json:"created_at"`
	UpdatedAt          time.Time           `json:"updated_at"`
}

type StreamCredentials struct {
	APIKey    string `json:"api_key"`
	UserToken string `json:"user_token"`
	UserID    string `json:"user_id"`
	CallID    string `json:"call_id"`
	CallType  string `json:"call_type"` // "livestream" or "default"
}

type LiveStreamHostInfo struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Username string  `json:"username"`
	ImageURL *string `json:"image_url"`
}

type LiveStreamWithDistanceResponse struct {
	LiveStreamResponse
	DistanceMeters float64 `json:"distance_meters"`
}

type CommentRequest struct {
	Content string `json:"content" validate:"required,min=1,max=500"`
}

type CommentResponse struct {
	ID        string           `json:"id"`
	StreamID  string           `json:"stream_id"`
	UserID    string           `json:"user_id"`
	Content   string           `json:"content"`
	IsPinned  bool             `json:"is_pinned"`
	User      *CommentUserInfo `json:"user,omitempty"`
	CreatedAt time.Time        `json:"created_at"`
}

type CommentUserInfo struct {
	Name     string  `json:"name"`
	Username string  `json:"username"`
	ImageURL *string `json:"image_url"`
}

type ViewerResponse struct {
	ID                   string          `json:"id"`
	StreamID             string          `json:"stream_id"`
	UserID               string          `json:"user_id"`
	WatchDurationSeconds int32           `json:"watch_duration_seconds"`
	HasLiked             bool            `json:"has_liked"`
	HasCommented         bool            `json:"has_commented"`
	CommentCount         int32           `json:"comment_count"`
	User                 *ViewerUserInfo `json:"user,omitempty"`
	JoinedAt             time.Time       `json:"joined_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

type ViewerUserInfo struct {
	Name     string  `json:"name"`
	Username string  `json:"username"`
	ImageURL *string `json:"image_url"`
}

type LiveStreamStatsResponse struct {
	ViewerCount     int32 `json:"viewer_count"`
	TotalViews      int32 `json:"total_views"`
	PeakViewerCount int32 `json:"peak_viewer_count"`
	LikeCount       int32 `json:"like_count"`
	CommentCount    int32 `json:"comment_count"`
	ShareCount      int32 `json:"share_count"`
}

type JoinLiveStreamResponse struct {
	ViewerID          string              `json:"viewer_id"`
	StreamID          string              `json:"stream_id"`
	CallID            string              `json:"call_id"`
	StreamCredentials *StreamCredentials  `json:"stream_credentials"` // Viewer credentials for GetStream
	Stream            *LiveStreamResponse `json:"stream,omitempty"`   // Full stream details
	Message           string              `json:"message"`
}
