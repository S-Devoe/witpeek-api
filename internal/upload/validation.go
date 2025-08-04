package upload

import (
	"github.com/witpeek/internal/cloudinary"
	"github.com/witpeek/internal/helpers/validator"
)

type UploadRequesParams struct {
	FileName string                  `json:"fileName"`
	FileType cloudinary.ResourceType `json:"fileType" example:"can be one of image, video, raw(\"raw\" is for files that are not images or videos)"`
}

func validateUploadRequest(v *validator.Validator, req *UploadRequesParams) {
	v.Check(req.FileName != "", "file name must be provided")
	v.Check(req.FileType != "", "file type must be provided")
	if req.FileType != cloudinary.ResourceImage && req.FileType != cloudinary.ResourceVideo && req.FileType != cloudinary.ResourceRaw {
		v.AddError("fileType must be one of: image, video, or raw")
	}
}
