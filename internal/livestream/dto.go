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
	ID                string              `json:"id" example:"01JD3QB2W4R0F6M8K1T7Y9C3PZ"`
	HostID            string              `json:"hostId" example:"01JD3Q9ZK8V7TQ4XG2N6M5R1HB"`
	StreamID          string              `json:"streamId" example:"01JD3QB2W4R0F6M8K1T7Y9C3PZ"`
	RoomID            string              `json:"roomId" example:"room_01JD3QB2W4R0F6M8K1T7Y9C3Q0"`
	Status            db.LiveStreamStatus `json:"status" example:"live"`
	ActualStartTime   *time.Time          `json:"actualStartTime" example:"2026-12-01T09:00:00Z"`
	EndTime           *time.Time          `json:"endTime"`
	LocationCode      string              `json:"locationCode" example:"NG-LA"`
	Latitude          float64             `json:"latitude" example:"6.5244"`
	Longitude         float64             `json:"longitude" example:"3.3792"`
	ViewerCount       int32               `json:"viewerCount" example:"4"`
	TotalViews        int32               `json:"totalViews" example:"9"`
	PeakViewerCount   int32               `json:"peakViewerCount" example:"6"`
	CommentCount      int32               `json:"commentCount" example:"3"`
	ShareCount        int32               `json:"shareCount" example:"0"`
	Host              *LiveStreamHostInfo `json:"host,omitempty"`
	StreamCredentials *StreamCredentials  `json:"streamCredentials,omitempty"` // GetStream authentication
	CreatedAt         time.Time           `json:"createdAt" example:"2026-12-01T09:00:00Z"`
	UpdatedAt         time.Time           `json:"updatedAt" example:"2026-12-01T09:05:00Z"`
}

type StreamCredentials struct {
	UserToken string `json:"userToken" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
	UserID    string `json:"userID" example:"01JD3Q9ZK8V7TQ4XG2N6M5R1HB"`
	CallID    string `json:"callID" example:"01JD3QB2W4R0F6M8K1T7Y9C3PZ"`
	CallType  string `json:"callType" example:"livestream"` // "livestream" or "default"
}

type LiveStreamHostInfo struct {
	ID       string  `json:"id" example:"01JD3Q9ZK8V7TQ4XG2N6M5R1HB"`
	Name     string  `json:"name" example:"Ada Obi"`
	Username string  `json:"username" example:"adaobi"`
	ImageURL *string `json:"imageUrl" example:"https://res.cloudinary.com/demo/image/upload/avatar.jpg"`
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
	ID           string  `json:"id" example:"01JD3QB2W4R0F6M8K1T7Y9C3PZ"`
	HostID       string  `json:"hostId" example:"01JD3Q9ZK8V7TQ4XG2N6M5R1HB"`
	StreamID     string  `json:"streamId" example:"01JD3QB2W4R0F6M8K1T7Y9C3PZ"`
	HostName     string  `json:"hostName" example:"Ada Obi"`
	HostUsername string  `json:"hostUsername" example:"adaobi"`
	HostImageURL *string `json:"hostImageUrl" example:"https://res.cloudinary.com/demo/image/upload/avatar.jpg"`
	LocationCode string  `json:"locationCode" example:"NG-LA"`
	Latitude     float64 `json:"latitude" example:"6.5244"`
	Longitude    float64 `json:"longitude" example:"3.3792"`
	ViewerCount  int32   `json:"viewerCount" example:"4"`
	// IsPrivate is true for a private alert, which is only returned to the
	// host and the host's trusted contacts.
	IsPrivate bool `json:"isPrivate" example:"false"`
}
