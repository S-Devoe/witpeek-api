package livestream

import (
	"github.com/witpeek/helpers/validator"
)

// ValidateCreateLiveStream validates the create live stream request
func ValidateCreateLiveStream(v *validator.Validator, req *CreateLiveStreamRequest) {
	v.Check(req.Title != "", "title is required")
	v.Check(len(req.Title) >= 1 && len(req.Title) <= 255, "title must be between 1 and 255 characters")
	v.Check(len(req.Description) <= 2000, "description must not exceed 2000 characters")
	v.Check(req.LocationCode != "", "location code is required")
	v.Check(len(req.LocationCode) == 2, "location code must be 2 characters")
	v.Check(req.Latitude >= -90 && req.Latitude <= 90, "latitude must be between -90 and 90")
	v.Check(req.Longitude >= -180 && req.Longitude <= 180, "longitude must be between -180 and 180")

	if req.MaxViewers != nil {
		v.Check(*req.MaxViewers >= 1, "max viewers must be at least 1")
	}
}

// ValidateUpdateLiveStream validates the update live stream request
func ValidateUpdateLiveStream(v *validator.Validator, req *UpdateLiveStreamRequest) {
	if req.Title != nil {
		v.Check(*req.Title != "", "title must not be empty")
		v.Check(len(*req.Title) >= 1 && len(*req.Title) <= 255, "title must be between 1 and 255 characters")
	}
	if req.Description != nil {
		v.Check(len(*req.Description) <= 2000, "description must not exceed 2000 characters")
	}
}

// ValidateUpdateStreamStatus validates the update stream status request
func ValidateUpdateStreamStatus(v *validator.Validator, req *UpdateStreamStatusRequest) {
	v.Check(req.Status != "", "status is required")
	validStatuses := []string{"scheduled", "live", "paused", "ended", "cancelled"}
	isValid := false
	for _, status := range validStatuses {
		if req.Status == status {
			isValid = true
			break
		}
	}
	v.Check(isValid, "status must be one of: scheduled, live, paused, ended, cancelled")
}

// ValidateComment validates the comment request
func ValidateComment(v *validator.Validator, req *CommentRequest) {
	v.Check(req.Content != "", "content is required")
	v.Check(len(req.Content) >= 1 && len(req.Content) <= 500, "content must be between 1 and 500 characters")
}
