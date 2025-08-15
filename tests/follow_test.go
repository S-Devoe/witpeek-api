package tests

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFollowUser(t *testing.T) {
	user1 := createVerifiedTestUser(t)
	user2 := createVerifiedTestUser(t)
	token := createTestToken(t, user1.ID, time.Hour)

	tests := []struct {
		name       string
		userID     string
		statusCode int
	}{
		{
			name:       "Valid follow request",
			userID:     user2.ID,
			statusCode: 200,
		},
		{
			name:       "Follow non-existent user",
			userID:     "01234567890123456789012345",
			statusCode: 404,
		},
		{
			name:       "Follow self",
			userID:     user1.ID,
			statusCode: 400,
		},
		{
			name:       "Invalid user ID format",
			userID:     "invalid-id",
			statusCode: 422,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/follow/%s", tt.userID), nil)
			require.NoError(t, err)
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)
		})
	}
}

func TestUnfollowUser(t *testing.T) {
	user1 := createVerifiedTestUser(t)
	user2 := createVerifiedTestUser(t)
	token := createTestToken(t, user1.ID, time.Hour)

	// First follow the user
	req, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/follow/%s", user2.ID), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	tests := []struct {
		name       string
		userID     string
		statusCode int
	}{
		{
			name:       "Valid unfollow request",
			userID:     user2.ID,
			statusCode: 204,
		},
		{
			name:       "Unfollow non-existent user",
			userID:     "01234567890123456789012345",
			statusCode: 404,
		},
		{
			name:       "Unfollow self",
			userID:     user1.ID,
			statusCode: 204, // Unfollow is idempotent - returns success even for invalid operations
		},
		{
			name:       "Invalid user ID format",
			userID:     "invalid-id",
			statusCode: 422,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest("DELETE", fmt.Sprintf("/api/v1/follow/remove/%s", tt.userID), nil)
			require.NoError(t, err)
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)
		})
	}
}

func TestFollowWorkflow(t *testing.T) {
	user1 := createVerifiedTestUser(t)
	user2 := createVerifiedTestUser(t)
	token := createTestToken(t, user1.ID, time.Hour)

	t.Run("Follow workflow", func(t *testing.T) {
		// Follow
		req, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/follow/%s", user2.ID), nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

		resp, err := testDeps.App.Test(req, -1)
		require.NoError(t, err)
		require.Equal(t, 200, resp.StatusCode)

		// Unfollow
		req, err = http.NewRequest("DELETE", fmt.Sprintf("/api/v1/follow/remove/%s", user2.ID), nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

		resp, err = testDeps.App.Test(req, -1)
		require.NoError(t, err)
		require.Equal(t, 204, resp.StatusCode)

		// Follow again
		req, err = http.NewRequest("POST", fmt.Sprintf("/api/v1/follow/%s", user2.ID), nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

		resp, err = testDeps.App.Test(req, -1)
		require.NoError(t, err)
		require.Equal(t, 200, resp.StatusCode)
	})
}

func TestFollowAuthenticationRequired(t *testing.T) {
	user := createVerifiedTestUser(t)

	tests := []struct {
		name       string
		method     string
		endpoint   string
		statusCode int
	}{
		{
			name:       "Follow without auth",
			method:     "POST",
			endpoint:   fmt.Sprintf("/api/v1/follow/%s", user.ID),
			statusCode: 401,
		},
		{
			name:       "Unfollow without auth",
			method:     "DELETE",
			endpoint:   fmt.Sprintf("/api/v1/follow/remove/%s", user.ID),
			statusCode: 401,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(tt.method, tt.endpoint, nil)
			require.NoError(t, err)

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)
		})
	}
}
