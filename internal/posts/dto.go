package posts

import (
	"time"

	db "github.com/witpeek/internal/db/sqlc"
)

type CreatePostResponse struct {
	ID                 string              `json:"id"`
	AuthorID           string              `json:"authorId"`
	Content            *string             `json:"content"`
	PostType           db.PostLocationType `json:"postType"`
	MediaData          *MediaDataParams    `json:"mediaData,omitempty"`
	LocationCode       string              `json:"locationCode"`
	CreatedAt          time.Time           `json:"createdAt"`
	IncidentResponseID *string             `json:"incidentId,omitempty"`
}

type PostResponse struct {
	ID                string              `json:"id"`
	AuthorID          string              `json:"authorId"`
	AuthorName        *string             `json:"authorName"`
	AuthorUsername    *string             `json:"authorUsername"`
	AuthorImageUrl    *string             `json:"authorImageUrl"`
	AuthorProfileType db.UserProfileType  `json:"authorProfileType"`
	Content           *string             `json:"content,omitempty"`
	PostType          db.PostLocationType `json:"postType"`
	MediaData         *MediaDataParams    `json:"mediaData,omitempty"`
	LocationCode      string              `json:"locationCode"`
	Latitude          float64             `json:"latitude"`
	Longitude         float64             `json:"longitude"`
	LikesCount        int32               `json:"likesCount"`
	CommentsCount     int32               `json:"commentsCount"`
	ViewsCount        int32               `json:"viewsCount"`
	IsPinned          bool                `json:"isPinned"`
	IsEdited          bool                `json:"isEdited"`
	EditedAt          *time.Time          `json:"editedAt,omitempty"`
	CreatedAt         time.Time           `json:"createdAt"`
	DeletedAt         *time.Time          `json:"deletedAt,omitempty"`
	IsLiked           bool                `json:"isLiked"`
}

type LikedPostResponse struct {
	Message string `json:"message"`
	PostID  string `json:"postId"`
	Liked   bool   `json:"liked"`
}

type ViewedPostResponse struct {
	Message string `json:"message"`
	PostID  string `json:"postId"`
	Viewed  bool   `json:"viewed"`
}

type EditPostResponse struct {
	Message string `json:"message"`
}
