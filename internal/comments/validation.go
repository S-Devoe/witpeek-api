package comments

import (
	"strings"

	"github.com/oklog/ulid"
	"github.com/witpeek/helpers/validator"
)

type MediaDataParams struct {
	FileUrl  string `json:"fileUrl" example:"https://example.com/file.jpg"`
	Name     string `json:"name" example:"file.jpg"`
	FileType string `json:"fileType" example:"image, video or audio"`
	MimeType string `json:"mimeType" example:"can be image/jpg or video/mp4 or audio/mpeg and co"`
}

type CreateCommentRequest struct {
	Content *string `json:"content" example:"This is my first comment!"`
	// MediaData *MediaDataParams `json:"mediaData"`
	PostID string `json:"postId" example:"01FZ8Z5K6K0Z7X1A2B3C4D5E6F"`
}

func validateCreateCommentRequest(v *validator.Validator, comment *CreateCommentRequest) {
	v.Check(comment.PostID != "", "postId must be provided")
	_, err := ulid.Parse(comment.PostID)
	if err != nil {
		v.Check(false, "postID must be a valid ULID")
	}

	if comment.Content == nil || strings.TrimSpace(*comment.Content) == "" {
		v.Check(false, "content must be provided")
	}

	// media := comment.MediaData
	// hasMedia := media != nil &&
	// 	strings.TrimSpace(media.FileUrl) != "" &&
	// 	strings.TrimSpace(media.Name) != "" &&
	// 	strings.TrimSpace(media.FileType) != "" &&
	// 	strings.TrimSpace(media.MimeType) != ""

	// if hasMedia {
	// 	v.Check(media.FileUrl != "", "mediaData.fileUrl must be provided")
	// 	v.Check(media.Name != "", "mediaData.name must be provided")
	// 	v.Check(media.FileType != "", "mediaData.fileType must be provided")
	// 	v.Check(media.MimeType != "", "mediaData.mimeType must be provided")
	// }

	// if !hasMedia {
	// 	hasContent := comment.Content != nil && helpers.StringToPGText(*comment.Content).Valid && strings.TrimSpace(*comment.Content) != ""
	// 	v.Check(hasContent, "content must be provided when media is not present")
	// }
}

func validateGetPaginatedCommentParams(v *validator.Validator, cursor *string) {

	if cursor != nil && strings.TrimSpace(*cursor) != "" {
		_, err := ulid.Parse(*cursor)
		if err != nil {
			v.Check(false, "cursor must be a valid ULID")
		}
	}

}

func validateGetPostCommentsParams(v *validator.Validator, postID string, cursor *string) {
	if strings.TrimSpace(postID) != "" {
		_, err := ulid.Parse(postID)
		if err != nil {
			v.Check(false, "post id must be a valid ULID")
		}
	}
	if cursor != nil && strings.TrimSpace(*cursor) != "" {
		_, err := ulid.Parse(*cursor)
		if err != nil {
			v.Check(false, "cursor must be a valid ULID")
		}
	}
}
