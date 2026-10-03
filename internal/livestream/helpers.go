package livestream

import (
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/witpeek/helpers"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
)

// Helper functions for converting between Go types and PostgreSQL types

func textToStringPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// getUserIDFromContext extracts the user ID from the authentication payload
func getUserIDFromContext(payload interface{}) (string, bool) {
	if payload == nil {
		return "", false
	}

	authPayload, ok := payload.(*tokenizer.Payload)
	if !ok {
		return "", false
	}

	return authPayload.Sub, true
}

// mapLiveStreamToResponse converts a database live stream to API response format
func mapLiveStreamToResponse(stream db.GetLiveStreamByIDRow) LiveStreamResponse {
	response := LiveStreamResponse{
		ID:              stream.ID,
		HostID:          stream.HostID,
		StreamID:        stream.StreamID,
		RoomID:          stream.RoomID,
		Status:          stream.Status,
		ActualStartTime: helpers.PGTimestamptzToTimeOrNil(stream.ActualStartTime),
		EndTime:         helpers.PGTimestamptzToTimeOrNil(stream.EndTime),
		LocationCode:    stream.LocationCode,
		Latitude:        stream.Latitude,
		Longitude:       stream.Longitude,
		ViewerCount:     stream.ViewerCount,
		TotalViews:      stream.TotalViews,
		PeakViewerCount: stream.PeakViewerCount,
		CommentCount:    stream.CommentCount,

		CreatedAt: stream.CreatedAt,
		UpdatedAt: stream.UpdatedAt,
	}

	// Add host info if available
	if stream.HostName.Valid {
		response.Host = &LiveStreamHostInfo{
			ID:       stream.HostID,
			Name:     stream.HostName.String,
			Username: stream.HostUsername.String,
			ImageURL: textToStringPtr(stream.HostImageUrl),
		}
	}

	return response
}
