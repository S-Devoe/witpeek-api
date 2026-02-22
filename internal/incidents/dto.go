package incidents

import (
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/users"
)

// Request DTOs
// (No CreateIncidentRequest, incidents are created automatically with posts/livestreams)

type RespondToIncidentRequest struct {
	Message *string `json:"message,omitempty"`
}

type DeactivateIncidentRequest struct {
	Reason *string `json:"reason,omitempty"`
}

type UpdateResponderStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=active completed cancelled"`
}

// Response DTOs
type IncidentResponse struct {
	ID                   string                     `json:"id"`
	SourceType           string                     `json:"sourceType"`
	SourceID             string                     `json:"sourceId"`
	AuthorID             string                     `json:"authorId"`
	IsResponseActive     bool                       `json:"isResponseActive"`
	DeactivatedAt        *string                    `json:"deactivatedAt,omitempty"`
	DeactivationReason   *string                    `json:"deactivationReason,omitempty"`
	ResponderCount       int64                      `json:"responderCount"`
	ActiveResponderCount int64                      `json:"activeResponderCount"`
	CreatedAt            string                     `json:"createdAt"`
	UpdatedAt            string                     `json:"updatedAt"`
	IncidentExists       bool                       `json:"incidentExists"`
	MedicalInfo          *users.MedicalInfoResponse `json:"medicalInfo,omitempty"`
}

type ResponderResponse struct {
	ID              string  `json:"id"`
	IncidentID      string  `json:"incidentId"`
	ResponderID     string  `json:"responderId"`
	Status          string  `json:"status"`
	ResponseMessage *string `json:"responseMessage,omitempty"`
	RespondedAt     string  `json:"respondedAt"`
	CompletedAt     *string `json:"completedAt,omitempty"`
	CancelledAt     *string `json:"cancelledAt,omitempty"`
	// User info
	FirstName *string `json:"firstName,omitempty"`
	LastName  *string `json:"lastName,omitempty"`
	Username  *string `json:"username,omitempty"`
	ImageUrl  *string `json:"imageUrl,omitempty"`
}

type MessageResponse struct {
	Message string `json:"message"`
}

// Helper functions to convert DB models to responses
func ToIncidentResponse(incident db.IncidentResponseSetting, incidentExists bool, responderCount, activeCount int64, medicalInfo *users.MedicalInfoResponse) *IncidentResponse {
	resp := &IncidentResponse{
		ID:                   incident.ID,
		SourceType:           string(incident.SourceType),
		SourceID:             incident.SourceID,
		AuthorID:             incident.AuthorID,
		IsResponseActive:     incident.IsResponseActive,
		ResponderCount:       responderCount,
		ActiveResponderCount: activeCount,
		CreatedAt:            incident.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:            incident.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		IncidentExists:       incidentExists,
		MedicalInfo:          medicalInfo,
	}

	if incident.DeactivatedAt.Valid {
		t := incident.DeactivatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		resp.DeactivatedAt = &t
	}

	if incident.DeactivationReason.Valid {
		resp.DeactivationReason = &incident.DeactivationReason.String
	}

	return resp
}

func ToResponderResponse(responder db.GetIncidentRespondersRow) *ResponderResponse {
	resp := &ResponderResponse{
		ID:          responder.ID,
		IncidentID:  responder.IncidentID,
		ResponderID: responder.ResponderID,
		Status:      string(responder.Status),
		RespondedAt: responder.RespondedAt.Format("2006-01-02T15:04:05Z07:00"),
	}

	if responder.ResponseMessage.Valid {
		resp.ResponseMessage = &responder.ResponseMessage.String
	}

	if responder.CompletedAt.Valid {
		t := responder.CompletedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		resp.CompletedAt = &t
	}

	if responder.CancelledAt.Valid {
		t := responder.CancelledAt.Time.Format("2006-01-02T15:04:05Z07:00")
		resp.CancelledAt = &t
	}

	if responder.FirstName.Valid {
		resp.FirstName = &responder.FirstName.String
	}

	if responder.LastName.Valid {
		resp.LastName = &responder.LastName.String
	}

	if responder.Username.Valid {
		resp.Username = &responder.Username.String
	}

	if responder.ImageUrl.Valid {
		resp.ImageUrl = &responder.ImageUrl.String
	}

	return resp
}
