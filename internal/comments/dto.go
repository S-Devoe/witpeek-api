package comments

import (
	"time"

	db "github.com/witpeek/internal/db/sqlc"
)

type GetCommentsResponse struct {
	ID                string             `json:"id"`
	AuthorID          string             `json:"authorId"`
	AuthorName        *string            `json:"authorName"`
	AuthorUsername    *string            `json:"authorUsername"`
	AuthorImageUrl    *string            `json:"authorImageUrl"`
	AuthorProfileType db.UserProfileType `json:"authorProfileType"`
	Content           *string            `json:"content,omitempty"`
	LikesCount        int32              `json:"likesCount"`
	IsLiked           bool               `json:"isLiked"`
	CreatedAt         time.Time          `json:"createdAt"`
	DeletedAt         *time.Time         `json:"deletedAt,omitempty"`
}
