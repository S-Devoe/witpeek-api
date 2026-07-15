package posts

import (
	"time"

	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
)

type CreatePostResponse struct {
	ID                 string           `json:"id"`
	AuthorID           string           `json:"authorId"`
	Content            *string          `json:"content"`
	MediaData          *MediaDataParams `json:"mediaData,omitempty"`
	LocationCode       string           `json:"locationCode"`
	CreatedAt          time.Time        `json:"createdAt"`
	IncidentResponseID *string          `json:"incidentId,omitempty"`
}

// ToLocalPostResponse, ToNationalPostResponse and ToInternationalPostResponse
// map a feed row to a PostResponse. The three feed row types are structurally
// identical but distinct Go types, so each has its own thin mapper.
func ToLocalPostResponse(post db.GetLocalPostsRow) PostResponse {
	mediaData, _ := UnmarshalMediaData(post.MediaData)
	return PostResponse{
		ID:                post.ID,
		AuthorID:          post.AuthorID,
		Content:           helpers.PGTextToStringOrNil(post.Content),
		MediaData:         mediaData,
		LocationCode:      post.LocationCode,
		CountryCode:       post.CountryCode,
		StateCode:         post.StateCode,
		Latitude:          post.Latitude,
		Longitude:         post.Longitude,
		LikesCount:        post.LikesCount,
		CommentsCount:     post.CommentsCount,
		ViewsCount:        post.ViewsCount,
		IsPinned:          post.IsPinned,
		IsEdited:          post.IsEdited,
		EditedAt:          helpers.PGTimestamptzToTimeOrNil(post.EditedAt),
		CreatedAt:         post.CreatedAt,
		DeletedAt:         helpers.PGTimestamptzToTimeOrNil(post.DeletedAt),
		IsLiked:           post.IsLiked,
		AuthorName:        helpers.PGTextToStringOrNil(post.AuthorName),
		AuthorUsername:    helpers.PGTextToStringOrNil(post.AuthorUsername),
		AuthorImageUrl:    helpers.PGTextToStringOrNil(post.AuthorImageUrl),
		AuthorProfileType: post.AuthorProfileType,
	}
}

func ToNationalPostResponse(post db.GetNationalPostsRow) PostResponse {
	mediaData, _ := UnmarshalMediaData(post.MediaData)
	return PostResponse{
		ID:                post.ID,
		AuthorID:          post.AuthorID,
		Content:           helpers.PGTextToStringOrNil(post.Content),
		MediaData:         mediaData,
		LocationCode:      post.LocationCode,
		CountryCode:       post.CountryCode,
		StateCode:         post.StateCode,
		Latitude:          post.Latitude,
		Longitude:         post.Longitude,
		LikesCount:        post.LikesCount,
		CommentsCount:     post.CommentsCount,
		ViewsCount:        post.ViewsCount,
		IsPinned:          post.IsPinned,
		IsEdited:          post.IsEdited,
		EditedAt:          helpers.PGTimestamptzToTimeOrNil(post.EditedAt),
		CreatedAt:         post.CreatedAt,
		DeletedAt:         helpers.PGTimestamptzToTimeOrNil(post.DeletedAt),
		IsLiked:           post.IsLiked,
		AuthorName:        helpers.PGTextToStringOrNil(post.AuthorName),
		AuthorUsername:    helpers.PGTextToStringOrNil(post.AuthorUsername),
		AuthorImageUrl:    helpers.PGTextToStringOrNil(post.AuthorImageUrl),
		AuthorProfileType: post.AuthorProfileType,
	}
}

func ToInternationalPostResponse(post db.GetInternationalPostsRow) PostResponse {
	mediaData, _ := UnmarshalMediaData(post.MediaData)
	return PostResponse{
		ID:                post.ID,
		AuthorID:          post.AuthorID,
		Content:           helpers.PGTextToStringOrNil(post.Content),
		MediaData:         mediaData,
		LocationCode:      post.LocationCode,
		CountryCode:       post.CountryCode,
		StateCode:         post.StateCode,
		Latitude:          post.Latitude,
		Longitude:         post.Longitude,
		LikesCount:        post.LikesCount,
		CommentsCount:     post.CommentsCount,
		ViewsCount:        post.ViewsCount,
		IsPinned:          post.IsPinned,
		IsEdited:          post.IsEdited,
		EditedAt:          helpers.PGTimestamptzToTimeOrNil(post.EditedAt),
		CreatedAt:         post.CreatedAt,
		DeletedAt:         helpers.PGTimestamptzToTimeOrNil(post.DeletedAt),
		IsLiked:           post.IsLiked,
		AuthorName:        helpers.PGTextToStringOrNil(post.AuthorName),
		AuthorUsername:    helpers.PGTextToStringOrNil(post.AuthorUsername),
		AuthorImageUrl:    helpers.PGTextToStringOrNil(post.AuthorImageUrl),
		AuthorProfileType: post.AuthorProfileType,
	}
}

// ToMapPostResponse maps a map-feed row to a PostResponse. The map payload is
// cached globally, so it carries no per-viewer state — IsLiked is always false.
func ToMapPostResponse(post db.GetPostsForMapRow) PostResponse {
	mediaData, _ := UnmarshalMediaData(post.MediaData)
	return PostResponse{
		ID:                post.ID,
		AuthorID:          post.AuthorID,
		Content:           helpers.PGTextToStringOrNil(post.Content),
		MediaData:         mediaData,
		LocationCode:      post.LocationCode,
		CountryCode:       post.CountryCode,
		StateCode:         post.StateCode,
		Latitude:          post.Latitude,
		Longitude:         post.Longitude,
		LikesCount:        post.LikesCount,
		CommentsCount:     post.CommentsCount,
		ViewsCount:        post.ViewsCount,
		IsPinned:          post.IsPinned,
		IsEdited:          post.IsEdited,
		EditedAt:          helpers.PGTimestamptzToTimeOrNil(post.EditedAt),
		CreatedAt:         post.CreatedAt,
		DeletedAt:         helpers.PGTimestamptzToTimeOrNil(post.DeletedAt),
		IsLiked:           false,
		AuthorName:        helpers.PGTextToStringOrNil(post.AuthorName),
		AuthorUsername:    helpers.PGTextToStringOrNil(post.AuthorUsername),
		AuthorImageUrl:    helpers.PGTextToStringOrNil(post.AuthorImageUrl),
		AuthorProfileType: post.AuthorProfileType,
	}
}

type PostResponse struct {
	ID                string             `json:"id"`
	AuthorID          string             `json:"authorId"`
	AuthorName        *string            `json:"authorName"`
	AuthorUsername    *string            `json:"authorUsername"`
	AuthorImageUrl    *string            `json:"authorImageUrl"`
	AuthorProfileType db.UserProfileType `json:"authorProfileType"`
	Content           *string            `json:"content,omitempty"`
	MediaData         *MediaDataParams   `json:"mediaData,omitempty"`
	LocationCode      string             `json:"locationCode"`
	CountryCode       string             `json:"countryCode"`
	StateCode         string             `json:"stateCode"`
	Latitude          float64            `json:"latitude"`
	Longitude         float64            `json:"longitude"`
	LikesCount        int32              `json:"likesCount"`
	CommentsCount     int32              `json:"commentsCount"`
	ViewsCount        int32              `json:"viewsCount"`
	IsPinned          bool               `json:"isPinned"`
	IsEdited          bool               `json:"isEdited"`
	EditedAt          *time.Time         `json:"editedAt,omitempty"`
	CreatedAt         time.Time          `json:"createdAt"`
	DeletedAt         *time.Time         `json:"deletedAt,omitempty"`
	IsLiked           bool               `json:"isLiked"`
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
