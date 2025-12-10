package posts

import (
	"strings"

	"github.com/oklog/ulid"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/validator"
	db "github.com/witpeek/internal/db/sqlc"
)

type MediaDataParams struct {
	FileUrl  string `json:"fileUrl" example:"https://example.com/file.jpg"`
	Name     string `json:"name" example:"file.jpg"`
	FileType string `json:"fileType" example:"image, video or audio"`
	MimeType string `json:"mimeType" example:"can be image/jpg or video/mp4 or audio/mpeg and co"`
}

type CreatePostRequest struct {
	Content      *string             `json:"content" example:"This is my first post!"`
	PostType     db.PostLocationType `json:"postType" example:"enter one of local, national or international"`
	MediaData    *MediaDataParams    `json:"mediaData"`
	Longitude    float64             `json:"longitude" example:"-73.935242"`
	Latitude     float64             `json:"latitude" example:"40.730610"`
	LocationCode string              `json:"locationCode" example:"NG-LA"`
}

func validateCreatePostRequest(v *validator.Validator, post *CreatePostRequest) {
	v.Check(post.LocationCode != "", "locationCode must be provided")

	v.Check(post.Latitude >= -90 && post.Latitude <= 90, "latitude must be between -90 and 90")
	v.Check(post.Longitude >= -180 && post.Longitude <= 180, "longitude must be between -180 and 180")

	validPostTypes := map[db.PostLocationType]bool{
		db.PostLocationTypeLocal:         true,
		db.PostLocationTypeNational:      true,
		db.PostLocationTypeInternational: true,
	}
	if _, ok := validPostTypes[post.PostType]; !ok {
		v.Check(false, "postType must be one of 'local', 'national', or 'international'")
	}

	media := post.MediaData
	hasMedia := media != nil &&
		strings.TrimSpace(media.FileUrl) != "" &&
		strings.TrimSpace(media.Name) != "" &&
		strings.TrimSpace(media.FileType) != "" &&
		strings.TrimSpace(media.MimeType) != ""

	if hasMedia {
		v.Check(media.FileUrl != "", "mediaData.fileUrl must be provided")
		v.Check(media.Name != "", "mediaData.name must be provided")
		v.Check(media.FileType != "", "mediaData.fileType must be provided")
		v.Check(media.MimeType != "", "mediaData.mimeType must be provided")
	}

	if !hasMedia {
		hasContent := post.Content != nil && helpers.StringToPGText(*post.Content).Valid && strings.TrimSpace(*post.Content) != ""
		v.Check(hasContent, "content must be provided when media is not present")
	}
}

func validateGetPaginatedPostsParams(v *validator.Validator, locationCode string, cursor *string, postType *db.PostLocationType) {
	v.Check(locationCode != "", "locationCode must be provided")

	if cursor != nil && strings.TrimSpace(*cursor) != "" {
		_, err := ulid.Parse(*cursor)
		if err != nil {
			v.Check(false, "cursor must be a valid ULID")
		}
	}

	if postType != nil {
		validPostTypes := map[db.PostLocationType]bool{
			db.PostLocationTypeLocal:         true,
			db.PostLocationTypeNational:      true,
			db.PostLocationTypeInternational: true,
		}
		if _, ok := validPostTypes[*postType]; !ok {
			v.Check(false, "postType must be one of 'local', 'national', or 'international'")
		}
	}
}

func validateGetPostByIdParams(v *validator.Validator, postId string) {
	if strings.TrimSpace(postId) != "" {
		_, err := ulid.Parse(postId)
		if err != nil {
			v.Check(false, "post id must be a valid ULID")
		}
	}
}

type UpdatePostRequest struct {
	Content   *string          `json:"content" example:"Updated content for my post."`
	MediaData *MediaDataParams `json:"mediaData"`
}

func validateUpdatePostRequest(v *validator.Validator, post *UpdatePostRequest) {
	media := post.MediaData
	hasMedia := media != nil &&
		strings.TrimSpace(media.FileUrl) != "" &&
		strings.TrimSpace(media.Name) != "" &&
		strings.TrimSpace(media.FileType) != "" &&
		strings.TrimSpace(media.MimeType) != ""

	if hasMedia {
		v.Check(media.FileUrl != "", "mediaData.fileUrl must be provided")
		v.Check(media.Name != "", "mediaData.name must be provided")
		v.Check(media.FileType != "", "mediaData.fileType must be provided")
		v.Check(media.MimeType != "", "mediaData.mimeType must be provided")
	}

	if !hasMedia {
		hasContent := post.Content != nil && helpers.StringToPGText(*post.Content).Valid && strings.TrimSpace(*post.Content) != ""
		v.Check(hasContent, "content must be provided when media is not present")
	}
}

func validatePostIdParam(v *validator.Validator, postId string) {
	_, err := ulid.Parse(postId)
	if err != nil {
		v.Check(false, "postId must be a valid ULID")
	}
}

const DefaultAuthorPostsLimit int32 = 10

type GetPostsByAuthorIdQuery struct {
	Limit int32 `query:"limit"`
	Page  int32 `query:"page"`
}

func validateGetPostsByAuthorIdQuery(v *validator.Validator, query *GetPostsByAuthorIdQuery) {
	v.Check(query.Limit > 0, "limit must be a positive integer")
	v.Check(query.Page > 0, "page must be a positive integer")
	if query.Limit > 100 {
		v.Check(false, "limit cannot exceed 100")
	}
	if query.Page > 100 {
		v.Check(false, "page cannot exceed 100")
	}
}
