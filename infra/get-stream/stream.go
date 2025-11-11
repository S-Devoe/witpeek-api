package getstream

import (
	"fmt"

	stream "github.com/GetStream/stream-go2/v8"
)

type GetStreamClient struct {
	client *stream.Client
	apiKey string
}

// StreamCredentials contains the credentials needed for the client to connect
type StreamCredentials struct {
	APIKey    string `json:"api_key"`
	UserToken string `json:"user_token"`
	UserID    string `json:"user_id"`
	CallID    string `json:"call_id"`
	CallType  string `json:"call_type"` // "livestream" or "default"
}

func NewGetStreamClient(key, secret string) (*GetStreamClient, error) {
	client, err := stream.New(key, secret)
	if err != nil {
		return nil, err
	}
	return &GetStreamClient{
		client: client,
		apiKey: key,
	}, nil
}

// GenerateLiveStreamCredentials generates credentials for a livestream session
func (c *GetStreamClient) GenerateLiveStreamCredentials(userID, callID string) (*StreamCredentials, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}
	if callID == "" {
		return nil, fmt.Errorf("callID cannot be empty")
	}

	// Generate user token
	userToken, err := c.client.CreateUserToken(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to generate user token: %w", err)
	}

	return &StreamCredentials{
		APIKey:    c.apiKey,
		UserToken: userToken,
		UserID:    userID,
		CallID:    callID,
		CallType:  "livestream",
	}, nil
}

// GenerateViewerCredentials generates credentials for a viewer to join a livestream
func (c *GetStreamClient) GenerateViewerCredentials(userID, callID string) (*StreamCredentials, error) {
	// Same as host credentials, but the frontend will use different permissions
	return c.GenerateLiveStreamCredentials(userID, callID)
}

// GetClient returns the underlying Stream client for advanced usage
func (c *GetStreamClient) GetClient() *stream.Client {
	return c.client
}
