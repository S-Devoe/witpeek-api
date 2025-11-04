package zegocloud

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

// ZegoClient handles ZegoCloud authentication and token generation
type ZegoClient struct {
	AppID        uint32
	ServerSecret string
}

// NewZegoClient creates a new ZegoCloud client
func NewZegoClient(appID uint32, serverSecret string) *ZegoClient {
	return &ZegoClient{
		AppID:        appID,
		ServerSecret: serverSecret,
	}
}

// TokenPayload represents the JWT payload for ZegoCloud authentication
type TokenPayload struct {
	AppID         uint32      `json:"app_id"`
	UserID        string      `json:"user_id"`
	RoomID        string      `json:"room_id"`
	PrivilegeMap  map[int]int `json:"privilege"`
	StreamIDList  []string    `json:"stream_id_list,omitempty"`
	EffectiveTime int64       `json:"effective_time_in_seconds"`
}

// Privilege constants for ZegoCloud
const (
	PrivilegeLogin         = 1 // Login room privilege
	PrivilegePublishStream = 2 // Publish stream privilege
)

// GenerateToken generates a ZegoCloud authentication token
// This token is needed for users to join rooms and publish streams
func (z *ZegoClient) GenerateToken(userID, roomID string, privileges map[int]int, validDuration time.Duration) (string, error) {
	if z.AppID == 0 {
		return "", fmt.Errorf("ZegoCloud AppID not configured")
	}
	if z.ServerSecret == "" {
		return "", fmt.Errorf("ZegoCloud ServerSecret not configured")
	}

	// Set default privileges if none provided
	if privileges == nil {
		privileges = map[int]int{
			PrivilegeLogin:         1, // Enable login
			PrivilegePublishStream: 1, // Enable publishing
		}
	}

	// Create payload
	payload := TokenPayload{
		AppID:         z.AppID,
		UserID:        userID,
		RoomID:        roomID,
		PrivilegeMap:  privileges,
		EffectiveTime: int64(validDuration.Seconds()),
	}

	// Convert payload to JSON
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("failed to marshal payload: %w", err)
	}

	// Create token header
	header := map[string]interface{}{
		"alg": "HS256",
		"typ": "JWT",
	}

	headerBytes, err := json.Marshal(header)
	if err != nil {
		return "", fmt.Errorf("failed to marshal header: %w", err)
	}

	// Base64 encode header and payload
	encodedHeader := base64.RawURLEncoding.EncodeToString(headerBytes)
	encodedPayload := base64.RawURLEncoding.EncodeToString(payloadBytes)

	// Create signature
	message := fmt.Sprintf("%s.%s", encodedHeader, encodedPayload)
	signature := z.generateSignature(message)

	// Combine to create final token
	token := fmt.Sprintf("%s.%s", message, signature)

	return token, nil
}

// generateSignature creates HMAC-SHA256 signature
func (z *ZegoClient) generateSignature(message string) string {
	h := hmac.New(sha256.New, []byte(z.ServerSecret))
	h.Write([]byte(message))
	signature := base64.RawURLEncoding.EncodeToString(h.Sum(nil))
	return signature
}

// GenerateHostToken generates a token for stream hosts with full privileges
func (z *ZegoClient) GenerateHostToken(userID, roomID string, validDuration time.Duration) (string, error) {
	privileges := map[int]int{
		PrivilegeLogin:         1, // Can login
		PrivilegePublishStream: 1, // Can publish stream
	}
	return z.GenerateToken(userID, roomID, privileges, validDuration)
}

// GenerateViewerToken generates a token for stream viewers (login only, no publish)
func (z *ZegoClient) GenerateViewerToken(userID, roomID string, validDuration time.Duration) (string, error) {
	privileges := map[int]int{
		PrivilegeLogin:         1, // Can login
		PrivilegePublishStream: 0, // Cannot publish stream
	}
	return z.GenerateToken(userID, roomID, privileges, validDuration)
}

// TokenResponse represents the response sent to frontend with ZegoCloud credentials
type TokenResponse struct {
	AppID     uint32 `json:"app_id"`
	UserID    string `json:"user_id"`
	RoomID    string `json:"room_id"`
	StreamID  string `json:"stream_id"`
	Token     string `json:"token"`
	ExpiresIn int64  `json:"expires_in"` // seconds
}

// GenerateStreamCredentials generates complete credentials for starting a stream
func (z *ZegoClient) GenerateStreamCredentials(userID, roomID, streamID string) (*TokenResponse, error) {
	// Token valid for 24 hours
	validDuration := 24 * time.Hour

	token, err := z.GenerateHostToken(userID, roomID, validDuration)
	if err != nil {
		return nil, err
	}

	return &TokenResponse{
		AppID:     z.AppID,
		UserID:    userID,
		RoomID:    roomID,
		StreamID:  streamID,
		Token:     token,
		ExpiresIn: int64(validDuration.Seconds()),
	}, nil
}

// GenerateViewerCredentials generates credentials for viewers to join a stream
func (z *ZegoClient) GenerateViewerCredentials(userID, roomID, streamID string) (*TokenResponse, error) {
	// Token valid for 24 hours
	validDuration := 24 * time.Hour

	token, err := z.GenerateViewerToken(userID, roomID, validDuration)
	if err != nil {
		return nil, err
	}

	return &TokenResponse{
		AppID:     z.AppID,
		UserID:    userID,
		RoomID:    roomID,
		StreamID:  streamID,
		Token:     token,
		ExpiresIn: int64(validDuration.Seconds()),
	}, nil
}
