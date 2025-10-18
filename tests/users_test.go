package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/users"
)

func TestGetLoggedInUser(t *testing.T) {
	user := createVerifiedTestUser(t)

	tests := []struct {
		name       string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Valid request with token",
			token:      createTestToken(t, user.ID, time.Hour),
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "No token",
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
		{
			name:       "Invalid token",
			token:      "invalid.token.here",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest("GET", "/api/v1/users/me", nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				// Parse wrapped response like registration endpoint
				type WrappedUserResponse struct {
					Message    string                         `json:"message"`
					StatusCode int                            `json:"statusCode"`
					Success    bool                           `json:"success"`
					Data       users.UserResponseWithLocation `json:"data"`
				}

				var wrappedResponse WrappedUserResponse
				err = json.NewDecoder(resp.Body).Decode(&wrappedResponse)
				require.NoError(t, err)
				require.Equal(t, user.ID, wrappedResponse.Data.ID)
				require.Equal(t, user.PhoneNumber, wrappedResponse.Data.PhoneNumber)
			}
		})
	}
}

func TestUpdateUser(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	// Generate unique email using timestamp
	uniqueEmail := fmt.Sprintf("john%d@example.com", time.Now().UnixNano())
	// profileType := db.UserProfileTypeResponder

	var profileType db.UserProfileType
	if rand.Intn(2) == 0 {
		profileType = db.UserProfileTypeCivilian
	} else {
		profileType = db.UserProfileTypeResponder
	}

	tests := []struct {
		name       string
		body       interface{}
		statusCode int
		checkBody  bool
	}{
		{
			name: "Update FirstName and LastName",
			body: users.UpdateUserRequest{
				FirstName: stringPtr("John"),
				LastName:  stringPtr("Doe"),
			},
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Update profile type",
			body: users.UpdateUserRequest{
				ProfileType: &profileType,
			},
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Update Username",
			body: users.UpdateUserRequest{
				Username: stringPtr(helpers.GenerateRandomUserName() + user.ID[:8] + strconv.Itoa(rand.Intn(1000)+1)),
			},
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Update email",
			body: users.UpdateUserRequest{
				Email: stringPtr(uniqueEmail),
			},
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Update image URL",
			body: users.UpdateUserRequest{
				ImageUrl: stringPtr("https://example.com/image.jpg"),
			},
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Invalid email",
			body: users.UpdateUserRequest{
				Email: stringPtr("invalid-email"),
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
		{
			name: "Empty first name and last name",
			body: users.UpdateUserRequest{
				FirstName: stringPtr(""),
				LastName:  stringPtr(""),
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
		{
			name: "Invalid image URL",
			body: users.UpdateUserRequest{
				ImageUrl: stringPtr("not-a-url"),
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("PATCH", "/api/v1/users/me", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				// Parse wrapped response like registration endpoint
				type WrappedUserResponse struct {
					Message    string                         `json:"message"`
					StatusCode int                            `json:"statusCode"`
					Success    bool                           `json:"success"`
					Data       users.UserResponseWithLocation `json:"data"`
				}

				var wrappedResponse WrappedUserResponse
				err = json.NewDecoder(resp.Body).Decode(&wrappedResponse)
				require.NoError(t, err)
				require.Equal(t, user.ID, wrappedResponse.Data.ID)
			}
		})
	}
}

func TestUpdateUserLocation(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	tests := []struct {
		name       string
		body       interface{}
		statusCode int
	}{
		{
			name: "Valid location",
			body: users.UpdateUserLocationRequest{
				Latitude:  37.7749,
				Longitude: -122.4194,
			},
			statusCode: 200,
		},
		{
			name: "Zero coordinates (valid)",
			body: users.UpdateUserLocationRequest{
				Latitude:  0.0,
				Longitude: 0.0,
			},
			statusCode: 200,
		},
		{
			name: "Invalid latitude (too high)",
			body: users.UpdateUserLocationRequest{
				Latitude:  91.0,
				Longitude: 0.0,
			},
			statusCode: 422, // API returns 422 for validation errors
		},
		{
			name: "Invalid latitude (too low)",
			body: users.UpdateUserLocationRequest{
				Latitude:  -91.0,
				Longitude: 0.0,
			},
			statusCode: 422, // API returns 422 for validation errors
		},
		{
			name: "Invalid longitude (too high)",
			body: users.UpdateUserLocationRequest{
				Latitude:  0.0,
				Longitude: 181.0,
			},
			statusCode: 422, // API returns 422 for validation errors
		},
		{
			name: "Invalid longitude (too low)",
			body: users.UpdateUserLocationRequest{
				Latitude:  0.0,
				Longitude: -181.0,
			},
			statusCode: 422, // API returns 422 for validation errors
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("PATCH", "/api/v1/users/location", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)
		})
	}
}

func TestToggleUserLocationSharing(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	req, err := http.NewRequest("PATCH", "/api/v1/users/location/toggle", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)

	require.Equal(t, 200, resp.StatusCode)
}

func TestGetUsersNearby(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	tests := []struct {
		name       string
		query      string
		statusCode int
	}{
		{
			name:       "Valid nearby request",
			query:      "?latitude=37.7749&longitude=-122.4194&limit=10&page=1",
			statusCode: 200,
		},
		{
			name:       "Missing latitude",
			query:      "?longitude=-122.4194&limit=10&page=1",
			statusCode: 200, // API may provide defaults instead of errors
		},
		{
			name:       "Missing longitude",
			query:      "?latitude=37.7749&limit=10&page=1",
			statusCode: 200, // API may provide defaults instead of errors
		},
		{
			name:       "Invalid latitude",
			query:      "?latitude=91&longitude=-122.4194&limit=10&page=1",
			statusCode: 422, // API returns 422 for validation errors
		},
		{
			name:       "Invalid longitude",
			query:      "?latitude=37.7749&longitude=181&limit=10&page=1",
			statusCode: 422, // API returns 422 for validation errors
		},
		{
			name:       "Invalid limit (too high)",
			query:      "?latitude=37.7749&longitude=-122.4194&limit=101&page=1",
			statusCode: 422, // API returns 422 for validation errors
		},
		{
			name:       "Invalid page (too high)",
			query:      "?latitude=37.7749&longitude=-122.4194&limit=10&page=101",
			statusCode: 422, // API returns 422 for validation errors
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest("GET", "/api/v1/users/nearby"+tt.query, nil)
			require.NoError(t, err)
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)
		})
	}
}

func TestGetOtherUserProfile(t *testing.T) {
	user1 := createVerifiedTestUser(t)
	user2 := createVerifiedTestUser(t)
	token := createTestToken(t, user1.ID, time.Hour)

	tests := []struct {
		name       string
		userID     string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Valid user ID",
			userID:     user2.ID,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Non-existent user",
			userID:     "01234567890123456789012345",
			statusCode: 404,
			checkBody:  false,
		},
		{
			name:       "Invalid user ID format",
			userID:     "invalid-id",
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest("GET", fmt.Sprintf("/api/v1/users/%s", tt.userID), nil)
			require.NoError(t, err)
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				// Parse wrapped response like other endpoints
				type WrappedUserResponse struct {
					Message    string                         `json:"message"`
					StatusCode int                            `json:"statusCode"`
					Success    bool                           `json:"success"`
					Data       users.UserResponseWithLocation `json:"data"`
				}

				var wrappedResponse WrappedUserResponse
				err = json.NewDecoder(resp.Body).Decode(&wrappedResponse)
				require.NoError(t, err)
				require.NotEmpty(t, wrappedResponse.Data.ID)
			}
		})
	}
}

// Helper function to create string pointer
func stringPtr(s string) *string {
	return &s
}
