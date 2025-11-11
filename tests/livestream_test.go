package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/livestream"
)

// Helper functions for livestream tests

func createTestLiveStream(t *testing.T, hostID string) db.CreateLiveStreamRow {
	streamID, err := helpers.GenerateULID()
	require.NoError(t, err)

	roomID, err := helpers.GenerateULID()
	require.NoError(t, err)

	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	stream, err := testDeps.Store.CreateLiveStream(context.Background(), db.CreateLiveStreamParams{
		ID:           id.String(),
		HostID:       hostID,
		StreamID:     streamID.String(),
		RoomID:       roomID.String(),
		Status:       db.LiveStreamStatusScheduled,
		LocationCode: "NG-LA",
		Longitude:    3.3792,
		Latitude:     6.5244,
	})
	require.NoError(t, err)
	require.NotEmpty(t, stream)

	return stream
}

// TestCreateLiveStream tests the create livestream endpoint
func TestCreateLiveStream(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	tests := []struct {
		name       string
		body       interface{}
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name: "Valid livestream creation",
			body: livestream.CreateLiveStreamRequest{
				LocationCode: "NG-LA",
				Latitude:     6.5244,
				Longitude:    3.3792,
			},
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Missing required fields",
			body: livestream.CreateLiveStreamRequest{
				LocationCode: "NG",
			},
			token:      token,
			statusCode: 422,
			checkBody:  false,
		},
		{
			name: "Unauthorized - no token",
			body: livestream.CreateLiveStreamRequest{
				LocationCode: "NG-LA",
				Latitude:     6.5244,
				Longitude:    3.3792,
			},
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", "/api/v1/livestreams", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type WrappedResponse struct {
					Message    string                        `json:"message"`
					StatusCode int                           `json:"statusCode"`
					Success    bool                          `json:"success"`
					Data       livestream.LiveStreamResponse `json:"data"`
				}
				var response WrappedResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.NotEmpty(t, response.Data.StreamID)
				require.NotEmpty(t, response.Data.StreamCredentials)
				require.NotEmpty(t, response.Data.StreamCredentials.APIKey)
				require.NotEmpty(t, response.Data.StreamCredentials.UserToken)
			}
		})
	}
}

// TestJoinLiveStream tests the join livestream endpoint
func TestJoinLiveStream(t *testing.T) {
	// Create host user and stream
	host := createVerifiedTestUser(t)
	stream := createTestLiveStream(t, host.ID)

	// Update stream to live status
	err := testDeps.Store.UpdateLiveStreamStatus(context.Background(), db.UpdateLiveStreamStatusParams{
		ID:     stream.ID,
		Status: db.LiveStreamStatusLive,
	})
	require.NoError(t, err)

	// Create viewer user
	viewer := createVerifiedTestUser(t)
	viewerToken := createTestToken(t, viewer.ID, time.Hour)

	tests := []struct {
		name       string
		streamID   string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Valid join livestream",
			streamID:   stream.StreamID,
			token:      viewerToken,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Join non-existent stream",
			streamID:   "non-existent-stream-id",
			token:      viewerToken,
			statusCode: 404,
			checkBody:  false,
		},
		{
			name:       "Unauthorized - no token",
			streamID:   stream.StreamID,
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := fmt.Sprintf("/api/v1/livestream/%s/join", tt.streamID)
			req, err := http.NewRequest("POST", url, nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type WrappedResponse struct {
					Message    string                            `json:"message"`
					StatusCode int                               `json:"statusCode"`
					Success    bool                              `json:"success"`
					Data       livestream.JoinLiveStreamResponse `json:"data"`
				}
				var response WrappedResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.NotEmpty(t, response.Data.StreamCredentials)
				require.NotEmpty(t, response.Data.StreamCredentials.UserToken)
				require.Equal(t, tt.streamID, response.Data.StreamID)
			}
		})
	}
}

// TestLeaveLiveStream tests the leave livestream endpoint
func TestLeaveLiveStream(t *testing.T) {
	// Create host user and stream
	host := createVerifiedTestUser(t)
	stream := createTestLiveStream(t, host.ID)

	// Update stream to live status
	err := testDeps.Store.UpdateLiveStreamStatus(context.Background(), db.UpdateLiveStreamStatusParams{
		ID:     stream.ID,
		Status: db.LiveStreamStatusLive,
	})
	require.NoError(t, err)

	// Create viewer user and join stream
	viewer := createVerifiedTestUser(t)
	viewerToken := createTestToken(t, viewer.ID, time.Hour)

	_, err = testDeps.Store.UpsertLiveStreamViewer(context.Background(), db.UpsertLiveStreamViewerParams{
		StreamID: stream.ID,
		UserID:   viewer.ID,
	})
	require.NoError(t, err)

	tests := []struct {
		name       string
		streamID   string
		token      string
		statusCode int
	}{
		{
			name:       "Valid leave livestream",
			streamID:   stream.StreamID,
			token:      viewerToken,
			statusCode: 200,
		},
		{
			name:       "Leave non-existent stream",
			streamID:   "non-existent-stream-id",
			token:      viewerToken,
			statusCode: 404,
		},
		{
			name:       "Unauthorized - no token",
			streamID:   stream.StreamID,
			token:      "",
			statusCode: 401,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := fmt.Sprintf("/api/v1/livestream/%s/leave", tt.streamID)
			req, err := http.NewRequest("POST", url, nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)
		})
	}
}

// TestEndLiveStream tests the end livestream endpoint
func TestEndLiveStream(t *testing.T) {
	// Create host user and stream
	host := createVerifiedTestUser(t)
	hostToken := createTestToken(t, host.ID, time.Hour)
	stream := createTestLiveStream(t, host.ID)

	// Update stream to live status
	err := testDeps.Store.UpdateLiveStreamStatus(context.Background(), db.UpdateLiveStreamStatusParams{
		ID:     stream.ID,
		Status: db.LiveStreamStatusLive,
	})
	require.NoError(t, err)

	// Create another user (not the host)
	otherUser := createVerifiedTestUser(t)
	otherToken := createTestToken(t, otherUser.ID, time.Hour)

	tests := []struct {
		name       string
		streamID   string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Valid end livestream by host",
			streamID:   stream.StreamID,
			token:      hostToken,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Forbidden - non-host trying to end stream",
			streamID:   stream.StreamID,
			token:      otherToken,
			statusCode: 403,
			checkBody:  false,
		},
		{
			name:       "End non-existent stream",
			streamID:   "non-existent-stream-id",
			token:      hostToken,
			statusCode: 404,
			checkBody:  false,
		},
		{
			name:       "Unauthorized - no token",
			streamID:   stream.StreamID,
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create a fresh stream for each test
			if tt.name == "Valid end livestream by host" {
				freshStream := createTestLiveStream(t, host.ID)
				err := testDeps.Store.UpdateLiveStreamStatus(context.Background(), db.UpdateLiveStreamStatusParams{
					ID:     freshStream.ID,
					Status: db.LiveStreamStatusLive,
				})
				require.NoError(t, err)
				tt.streamID = freshStream.StreamID
			}

			url := fmt.Sprintf("/api/v1/livestream/%s/end", tt.streamID)
			req, err := http.NewRequest("POST", url, nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type EndStreamResponse struct {
					Message      string `json:"message"`
					StreamID     string `json:"stream_id"`
					Duration     int64  `json:"duration"`
					TotalViews   int32  `json:"total_views"`
					PeakViewers  int32  `json:"peak_viewers"`
					ViewerCount  int32  `json:"viewer_count"`
					CommentCount int32  `json:"comment_count"`
				}
				type WrappedResponse struct {
					Message    string            `json:"message"`
					StatusCode int               `json:"statusCode"`
					Success    bool              `json:"success"`
					Data       EndStreamResponse `json:"data"`
				}
				var response WrappedResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.NotEmpty(t, response.Data.Message)
				require.NotEmpty(t, response.Data.StreamID)
			}
		})
	}
}

// TestGetLiveStreamsByStatus tests getting streams by status
func TestGetLiveStreamsByStatus(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	// Create test streams with different statuses
	_ = createTestLiveStream(t, user.ID) // stream1 - scheduled
	stream2 := createTestLiveStream(t, user.ID)

	// Update stream2 to live
	err := testDeps.Store.UpdateLiveStreamStatus(context.Background(), db.UpdateLiveStreamStatusParams{
		ID:     stream2.ID,
		Status: db.LiveStreamStatusLive,
	})
	require.NoError(t, err)

	tests := []struct {
		name       string
		status     string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Get live streams",
			status:     "live",
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Get scheduled streams",
			status:     "scheduled",
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Unauthorized - no token",
			status:     "live",
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := fmt.Sprintf("/api/v1/livestream?status=%s", tt.status)
			req, err := http.NewRequest("GET", url, nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type WrappedResponse struct {
					Message    string                          `json:"message"`
					StatusCode int                             `json:"statusCode"`
					Success    bool                            `json:"success"`
					Data       []livestream.LiveStreamResponse `json:"data"`
				}
				var response WrappedResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				// We should have at least the streams we created
				require.NotEmpty(t, response.Data)
			}
		})
	}
}

// TestGetNearbyLiveStreams tests getting nearby live streams
func TestGetNearbyLiveStreams(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	// Create a live stream
	stream := createTestLiveStream(t, user.ID)
	err := testDeps.Store.UpdateLiveStreamStatus(context.Background(), db.UpdateLiveStreamStatusParams{
		ID:     stream.ID,
		Status: db.LiveStreamStatusLive,
	})
	require.NoError(t, err)

	tests := []struct {
		name       string
		latitude   float64
		longitude  float64
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Get nearby streams - close location",
			latitude:   6.5244, // Same as stream location
			longitude:  3.3792,
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Get nearby streams - far location",
			latitude:   9.0820, // Abuja, Nigeria (far from Lagos)
			longitude:  7.5324,
			token:      token,
			statusCode: 200,
			checkBody:  false, // May not find streams
		},
		{
			name:       "Unauthorized - no token",
			latitude:   6.5244,
			longitude:  3.3792,
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := fmt.Sprintf("/api/v1/livestream/nearby?latitude=%f&longitude=%f", tt.latitude, tt.longitude)
			req, err := http.NewRequest("GET", url, nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type WrappedResponse struct {
					Message    string                          `json:"message"`
					StatusCode int                             `json:"statusCode"`
					Success    bool                            `json:"success"`
					Data       []livestream.LiveStreamResponse `json:"data"`
				}
				var response WrappedResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.NotEmpty(t, response.Data)
			}
		})
	}
}

// TestGetUserLiveStreamHistory tests getting a user's stream history
func TestGetUserLiveStreamHistory(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	// Create multiple streams for the user
	stream1 := createTestLiveStream(t, user.ID)
	stream2 := createTestLiveStream(t, user.ID)

	require.NotEmpty(t, stream1)
	require.NotEmpty(t, stream2)

	tests := []struct {
		name       string
		userID     string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Get own stream history",
			userID:     user.ID,
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Unauthorized - no token",
			userID:     user.ID,
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := fmt.Sprintf("/api/v1/livestream/user/%s/history", tt.userID)
			req, err := http.NewRequest("GET", url, nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type WrappedResponse struct {
					Message    string                          `json:"message"`
					StatusCode int                             `json:"statusCode"`
					Success    bool                            `json:"success"`
					Data       []livestream.LiveStreamResponse `json:"data"`
				}
				var response WrappedResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.GreaterOrEqual(t, len(response.Data), 2, "Should have at least 2 streams")
			}
		})
	}
}

// TestLiveStreamWebhooks tests the GetStream webhook endpoints
func TestStreamStartedWebhook(t *testing.T) {
	// Create a test stream
	host := createVerifiedTestUser(t)
	stream := createTestLiveStream(t, host.ID)

	webhookPayload := map[string]interface{}{
		"type": "call.live_started",
		"call": map[string]interface{}{
			"id":   stream.StreamID,
			"type": "livestream",
		},
		"created_at": time.Now().Unix(),
	}

	jsonBody, err := json.Marshal(webhookPayload)
	require.NoError(t, err)

	req, err := http.NewRequest("POST", "/api/v1/livestream/webhooks/stream-started", bytes.NewBuffer(jsonBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	// Note: In production, this would require webhook signature verification
	// For tests, we might need to mock or skip signature verification

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	// Verify stream status was updated to live
	updatedStream, err := testDeps.Store.GetLiveStreamByStreamID(context.Background(), stream.StreamID)
	require.NoError(t, err)
	require.Equal(t, db.LiveStreamStatusLive, updatedStream.Status)
}

func TestStreamEndedWebhook(t *testing.T) {
	// Create a test stream and set it to live
	host := createVerifiedTestUser(t)
	stream := createTestLiveStream(t, host.ID)

	err := testDeps.Store.UpdateLiveStreamStatus(context.Background(), db.UpdateLiveStreamStatusParams{
		ID:     stream.ID,
		Status: db.LiveStreamStatusLive,
	})
	require.NoError(t, err)

	webhookPayload := map[string]interface{}{
		"type": "call.ended",
		"call": map[string]interface{}{
			"id":   stream.StreamID,
			"type": "livestream",
		},
		"created_at": time.Now().Unix(),
	}

	jsonBody, err := json.Marshal(webhookPayload)
	require.NoError(t, err)

	req, err := http.NewRequest("POST", "/api/v1/livestream/webhooks/stream-ended", bytes.NewBuffer(jsonBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	// Verify stream status was updated to ended
	updatedStream, err := testDeps.Store.GetLiveStreamByStreamID(context.Background(), stream.StreamID)
	require.NoError(t, err)
	require.Equal(t, db.LiveStreamStatusEnded, updatedStream.Status)
}
