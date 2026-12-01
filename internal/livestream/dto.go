package livestream

import (
	"time"

	db "github.com/witpeek/internal/db/sqlc"
)

// DTOs for API requests/responses

type CreateLiveStreamRequest struct {
	LocationCode string  `json:"locationCode" validate:"required,len=2"`
	Latitude     float64 `json:"latitude" validate:"required,latitude"`
	Longitude    float64 `json:"longitude" validate:"required,longitude"`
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
	ID                string              `json:"id"`
	HostID            string              `json:"hostId"`
	StreamID          string              `json:"streamId"`
	RoomID            string              `json:"roomId"`
	Status            db.LiveStreamStatus `json:"status"`
	ActualStartTime   *time.Time          `json:"actualStartTime"`
	EndTime           *time.Time          `json:"endTime"`
	LocationCode      string              `json:"locationCode"`
	Latitude          float64             `json:"latitude"`
	Longitude         float64             `json:"longitude"`
	ViewerCount       int32               `json:"viewerCount"`
	TotalViews        int32               `json:"totalViews"`
	PeakViewerCount   int32               `json:"peakViewerCount"`
	CommentCount      int32               `json:"commentCount"`
	ShareCount        int32               `json:"shareCount"`
	Host              *LiveStreamHostInfo `json:"host,omitempty"`
	StreamCredentials *StreamCredentials  `json:"streamCredentials,omitempty"` // GetStream authentication
	CreatedAt         time.Time           `json:"createdAt"`
	UpdatedAt         time.Time           `json:"updatedAt"`
}

type StreamCredentials struct {
	UserToken string `json:"userToken"`
	UserID    string `json:"userID"`
	CallID    string `json:"callID"`
	CallType  string `json:"callType"` // "livestream" or "default"
}

type LiveStreamHostInfo struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Username string  `json:"username"`
	ImageURL *string `json:"imageUrl"`
}

type LiveStreamWithDistanceResponse struct {
	LiveStreamResponse
	DistanceMeters float64 `json:"distanceMeters"`
}

type CommentRequest struct {
	Content string `json:"content" validate:"required,min=1,max=500"`
}

type CommentResponse struct {
	ID        string           `json:"id"`
	StreamID  string           `json:"streamId"`
	UserID    string           `json:"userId"`
	Content   string           `json:"content"`
	IsPinned  bool             `json:"isPinned"`
	User      *CommentUserInfo `json:"user,omitempty"`
	CreatedAt time.Time        `json:"createdAt"`
}

type CommentUserInfo struct {
	Name     string  `json:"name"`
	Username string  `json:"username"`
	ImageURL *string `json:"imageUrl"`
}

type ViewerResponse struct {
	ID                   string          `json:"id"`
	StreamID             string          `json:"streamId"`
	UserID               string          `json:"userId"`
	WatchDurationSeconds int32           `json:"watchDurationSeconds"`
	HasLiked             bool            `json:"hasLiked"`
	HasCommented         bool            `json:"hasCommented"`
	CommentCount         int32           `json:"commentCount"`
	User                 *ViewerUserInfo `json:"user,omitempty"`
	JoinedAt             time.Time       `json:"joinedAt"`
	UpdatedAt            time.Time       `json:"updatedAt"`
}

type ViewerUserInfo struct {
	Name     string  `json:"name"`
	Username string  `json:"username"`
	ImageURL *string `json:"imageUrl"`
}

type LiveStreamStatsResponse struct {
	ViewerCount     int32 `json:"viewerCount"`
	TotalViews      int32 `json:"totalViews"`
	PeakViewerCount int32 `json:"peakViewerCount"`
	LikeCount       int32 `json:"likeCount"`
	CommentCount    int32 `json:"commentCount"`
	ShareCount      int32 `json:"shareCount"`
}

type JoinLiveStreamResponse struct {
	ViewerID          string              `json:"viewer_id"`
	StreamID          string              `json:"stream_id"`
	CallID            string              `json:"call_id"`
	StreamCredentials *StreamCredentials  `json:"stream_credentials"` // Viewer credentials for GetStream
	Stream            *LiveStreamResponse `json:"stream,omitempty"`   // Full stream details
	Message           string              `json:"message"`
}

// LiveUserResponse is a single live-user entry returned by GetLiveUsersHandler.
type LiveUserResponse struct {
	ID           string  `json:"id"`
	HostID       string  `json:"hostId"`
	StreamID     string  `json:"streamId"`
	HostName     string  `json:"hostName"`
	HostUsername string  `json:"hostUsername"`
	HostImageURL *string `json:"hostImageUrl"`
	LocationCode string  `json:"locationCode"`
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
	ViewerCount  int32   `json:"viewerCount"`
	// IsPrivate is true for a private alert, which is only returned to the
	// host and the host's trusted contacts.
	IsPrivate bool `json:"isPrivate"`
}
