package getstream

import (
	"context"
	"fmt"
	"log"
	"time"

	stream "github.com/GetStream/getstream-go"
)

type GetStreamClient struct {
	client *stream.Stream
	apiKey string
}

type StreamCredentials struct {
	// APIKey    string `json:"apiKey"`
	UserToken string `json:"userToken"`
	UserID    string `json:"userID"`
	CallID    string `json:"callID"`
	CallType  string `json:"callType"` // "livestream" or "default"
}

func NewGetStreamClient(key, secret string) (*GetStreamClient, error) {
	client, err := stream.NewClient(key, secret, stream.WithTimeout(10_000*time.Millisecond))
	if err != nil {
		return nil, err
	}
	return &GetStreamClient{
		client: client,
		apiKey: key,
	}, nil
}

func (c *GetStreamClient) GenerateLiveStreamCredentials(ctx context.Context, userID, callID, userName, userImage string) (*StreamCredentials, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}
	if callID == "" {
		return nil, fmt.Errorf("callID cannot be empty")
	}

	response, err := c.client.UpdateUsers(ctx, &stream.UpdateUsersRequest{
		Users: map[string]stream.UserRequest{
			userID: {
				ID:    userID,
				Name:  stream.PtrTo(userName),
				Image: stream.PtrTo(userImage),
				// Custom: map[string]any{"color": "blue"},
			},
		},
	})

	log.Println("GetStream update user response:", response)

	if err != nil {
		return nil, fmt.Errorf("failed to update user info on getstream: %w", err)
	}
	// create a user token valid for 24 hours
	token, err := c.client.CreateToken(userID, stream.WithExpiration(24*time.Hour))
	if err != nil {
		return nil, fmt.Errorf("failed to create user token: %w", err)
	}

	return &StreamCredentials{
		// APIKey:    c.apiKey,
		UserToken: token,
		UserID:    userID,
		CallID:    callID,
		CallType:  "livestream",
	}, nil
}

func (c *GetStreamClient) GenerateViewerCredentials(ctx context.Context, userID, callID, userName, userImage string) (*StreamCredentials, error) {

	return c.GenerateLiveStreamCredentials(ctx, userID, callID, userName, userImage)
}

func (c *GetStreamClient) GetClient() *stream.Stream {
	return c.client
}

func (c *GetStreamClient) CreateLiveStream(ctx context.Context, userID, callID string) (*stream.StreamResponse[stream.GetOrCreateCallResponse], error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}
	if callID == "" {
		return nil, fmt.Errorf("callID cannot be empty")
	}

	call := c.client.Video().Call("livestream", callID)

	callRequest := stream.GetOrCreateCallRequest{
		Data: &stream.CallRequest{
			CreatedByID: stream.PtrTo(userID),
			Members: []stream.MemberRequest{
				{
					UserID: userID,
					Role:   stream.PtrTo("host"),
				},
			},
		},
	}

	response, err := call.GetOrCreate(ctx, &callRequest)
	if err != nil {
		return nil, fmt.Errorf("failed to create livestream call: %w", err)
	}
	log.Println("GetStream getOrCreate call response:", response)

	return response, nil
}

func (c *GetStreamClient) JoinLiveStream(ctx context.Context, userID, callID string) (*stream.StreamResponse[stream.UpdateCallMembersResponse], error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}
	if callID == "" {
		return nil, fmt.Errorf("callID cannot be empty")
	}

	call := c.client.Video().Call("livestream", callID)

	response, err := call.UpdateCallMembers(ctx, &stream.UpdateCallMembersRequest{
		UpdateMembers: []stream.MemberRequest{
			{
				UserID: userID,
				Role:   stream.PtrTo("call_member"),
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to join livestream call: %w", err)
	}
	log.Println("GetStream getOrCreate call response:", response)

	return response, nil
}
