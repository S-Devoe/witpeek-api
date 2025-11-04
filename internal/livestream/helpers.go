package livestream

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
)

// Helper functions for converting between Go types and PostgreSQL types

func stringToText(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: s, Valid: true}
}

func textToStringPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func timeToTimestamp(t *time.Time) pgtype.Timestamp {
	if t == nil {
		return pgtype.Timestamp{Valid: false}
	}
	return pgtype.Timestamp{Time: *t, Valid: true}
}

func timestampToTimePtr(t pgtype.Timestamp) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func int32ToInt4(i *int32) pgtype.Int4 {
	if i == nil {
		return pgtype.Int4{Valid: false}
	}
	return pgtype.Int4{Int32: *i, Valid: true}
}

func int4ToInt32Ptr(i pgtype.Int4) *int32 {
	if !i.Valid {
		return nil
	}
	return &i.Int32
}

func stringToNumeric(s *string) pgtype.Numeric {
	if s == nil {
		return pgtype.Numeric{Valid: false}
	}
	// For now, just store as string - you may want to parse this properly
	return pgtype.Numeric{Valid: true}
}

func numericToStringPtr(n pgtype.Numeric) *string {
	if !n.Valid {
		return nil
	}
	// Convert numeric to string representation
	str := n.Int.String()
	return &str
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
		ID:                 stream.ID,
		HostID:             stream.HostID,
		StreamID:           stream.StreamID,
		RoomID:             stream.RoomID,
		Title:              stream.Title,
		Description:        textToStringPtr(stream.Description),
		ThumbnailURL:       textToStringPtr(stream.ThumbnailUrl),
		Status:             stream.Status,
		ScheduledStartTime: timestampToTimePtr(stream.ScheduledStartTime),
		ActualStartTime:    timestampToTimePtr(stream.ActualStartTime),
		EndTime:            timestampToTimePtr(stream.EndTime),
		LocationCode:       stream.LocationCode,
		Latitude:           stream.Latitude.(float64),
		Longitude:          stream.Longitude.(float64),
		ViewerCount:        stream.ViewerCount,
		TotalViews:         stream.TotalViews,
		PeakViewerCount:    stream.PeakViewerCount,
		LikeCount:          stream.LikeCount,
		CommentCount:       stream.CommentCount,
		ShareCount:         stream.ShareCount,
		IsPublic:           stream.IsPublic,
		AllowComments:      stream.AllowComments,
		AllowScreenShare:   stream.AllowScreenShare,
		MaxViewers:         int4ToInt32Ptr(stream.MaxViewers),
		IsPremium:          stream.IsPremium,
		TicketPrice:        numericToStringPtr(stream.TicketPrice),
		CreatedAt:          stream.CreatedAt.Time,
		UpdatedAt:          stream.UpdatedAt.Time,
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
