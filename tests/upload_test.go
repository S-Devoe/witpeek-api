package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type UploadRequest struct {
	FileName string `json:"fileName"`
	FileType string `json:"fileType"`
}

type UploadResponse struct {
	Message    string `json:"message"`
	StatusCode int    `json:"statusCode"`
	Success    bool   `json:"success"`
	Data       struct {
		UploadURL string `json:"uploadUrl"`
		PublicID  string `json:"publicId"`
	} `json:"data"`
}

func TestUploadFile(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	tests := []struct {
		name       string
		body       UploadRequest
		statusCode int
		checkBody  bool
	}{
		{
			name: "Valid image upload request",
			body: UploadRequest{
				FileName: "profile",
				FileType: "image",
			},
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Valid video upload request",
			body: UploadRequest{
				FileName: "video",
				FileType: "video",
			},
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Valid raw file upload request",
			body: UploadRequest{
				FileName: "document",
				FileType: "raw",
			},
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Missing file name",
			body: UploadRequest{
				FileType: "image",
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
		{
			name: "Missing file type",
			body: UploadRequest{
				FileName: "test",
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
		{
			name: "Invalid file type",
			body: UploadRequest{
				FileName: "test",
				FileType: "invalid",
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
		{
			name: "Empty file name",
			body: UploadRequest{
				FileName: "",
				FileType: "image",
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", "/api/v1/upload/", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				var response UploadResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.NotEmpty(t, response.Data.UploadURL)
				require.NotEmpty(t, response.Data.PublicID)
			}
		})
	}
}

func TestUploadFileAuthenticationRequired(t *testing.T) {
	// Test without authentication
	body := UploadRequest{
		FileName: "test.jpg",
		FileType: "image",
	}

	jsonBody, err := json.Marshal(body)
	require.NoError(t, err)

	req, err := http.NewRequest("POST", "/api/v1/upload/", bytes.NewBuffer(jsonBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	// No Authorization header

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)

	require.Equal(t, 401, resp.StatusCode)
}

func TestUploadFileInvalidToken(t *testing.T) {
	body := UploadRequest{
		FileName: "test.jpg",
		FileType: "image",
	}

	jsonBody, err := json.Marshal(body)
	require.NoError(t, err)

	req, err := http.NewRequest("POST", "/api/v1/upload/", bytes.NewBuffer(jsonBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer invalid.token.here")

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)

	require.Equal(t, 401, resp.StatusCode)
}

func TestUploadFileVariousTypes(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	fileTypes := []struct {
		name     string
		fileName string
		fileType string
	}{
		{
			name:     "JPEG image",
			fileName: "profile.jpg",
			fileType: "image",
		},
		{
			name:     "PNG image",
			fileName: "avatar.png",
			fileType: "image",
		},
		{
			name:     "MP4 video",
			fileName: "video.mp4",
			fileType: "video",
		},
		{
			name:     "MOV video",
			fileName: "clip.mov",
			fileType: "video",
		},
		{
			name:     "PDF document",
			fileName: "document.pdf",
			fileType: "raw",
		},
		{
			name:     "ZIP archive",
			fileName: "archive.zip",
			fileType: "raw",
		},
	}

	for _, ft := range fileTypes {
		t.Run(ft.name, func(t *testing.T) {
			body := UploadRequest{
				FileName: ft.fileName,
				FileType: ft.fileType,
			}

			jsonBody, err := json.Marshal(body)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", "/api/v1/upload/", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			// All valid file types should succeed
			require.Equal(t, 200, resp.StatusCode)

			var response UploadResponse
			err = json.NewDecoder(resp.Body).Decode(&response)
			require.NoError(t, err)
			require.True(t, response.Success)
			require.NotEmpty(t, response.Data.UploadURL)
		})
	}
}
