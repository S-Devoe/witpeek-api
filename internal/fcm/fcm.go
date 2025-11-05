package fcm

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"

	"github.com/witpeek/config"
	db "github.com/witpeek/internal/db/sqlc"
)

// FCMService handles Firebase Cloud Messaging operations
type FCMService struct {
	client    *messaging.Client
	projectID string
}

// NotificationPayload represents the data structure for notifications
type NotificationPayload struct {
	Title            string                 `json:"title"`
	Body             string                 `json:"body"`
	Data             map[string]string      `json:"data,omitempty"`
	NotificationType db.NotificationType    `json:"notification_type"`
	ReferenceID      string                 `json:"reference_id,omitempty"`
	CustomData       map[string]interface{} `json:"custom_data,omitempty"`
}

// SendResult represents the result of sending a notification
type SendResult struct {
	MessageID    string `json:"message_id"`
	Success      bool   `json:"success"`
	ErrorMessage string `json:"error_message,omitempty"`
}

// NewFCMService creates a new FCM service instance
func NewFCMService(cfg config.Config) (*FCMService, error) {
	ctx := context.Background()

	var app *firebase.App
	var err error

	// Try to initialize with service account key file first
	if cfg.FCMServiceAccountKeyFile != "" {
		opt := option.WithCredentialsFile(cfg.FCMServiceAccountKeyFile)
		app, err = firebase.NewApp(ctx, &firebase.Config{
			ProjectID: cfg.FCMProjectID,
		}, opt)
	} else if cfg.FCMPrivateKey != "" {
		// Use individual environment variables to create service account
		privateKey := strings.ReplaceAll(cfg.FCMPrivateKey, `\n`, "\n")

		serviceAccountKey := map[string]interface{}{
			"type":                        "service_account",
			"project_id":                  cfg.FCMProjectID,
			"private_key_id":              cfg.FCMPrivateKeyID,
			"private_key":                 privateKey,
			"client_email":                cfg.FCMClientEmail,
			"client_id":                   cfg.FCMClientID,
			"auth_uri":                    cfg.FCMAuthUri,
			"token_uri":                   cfg.FCMTokenURI,
			"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
			"client_x509_cert_url":        fmt.Sprintf("https://www.googleapis.com/robot/v1/metadata/x509/%s", cfg.FCMClientEmail),
			"universe_domain":             "googleapis.com",
		}

		jsonKey, err := json.Marshal(serviceAccountKey)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal service account key: %w", err)
		}

		opt := option.WithCredentialsJSON(jsonKey)
		app, err = firebase.NewApp(ctx, &firebase.Config{
			ProjectID: cfg.FCMProjectID,
		}, opt)

	} else {
		return nil, fmt.Errorf("FCM configuration is incomplete. Either set FCM_SERVICE_ACCOUNT_KEY file path or individual FCM environment variables")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to initialize Firebase app: %w", err)
	}

	client, err := app.Messaging(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create FCM client: %w", err)
	}

	log.Printf("FCM Service initialized successfully for project: %s", cfg.FCMProjectID)

	return &FCMService{
		client:    client,
		projectID: cfg.FCMProjectID,
	}, nil
}

// SendToToken sends a notification to a specific device token
func (f *FCMService) SendToToken(ctx context.Context, token string, payload NotificationPayload) (*SendResult, error) {
	// Convert custom data to string map for FCM
	dataMap := make(map[string]string)
	if payload.Data != nil {
		for k, v := range payload.Data {
			dataMap[k] = v
		}
	}

	// Add metadata
	dataMap["notification_type"] = string(payload.NotificationType)
	if payload.ReferenceID != "" {
		dataMap["reference_id"] = payload.ReferenceID
	}

	// Add custom data if provided
	if payload.CustomData != nil {
		for k, v := range payload.CustomData {
			if str, ok := v.(string); ok {
				dataMap[k] = str
			} else {
				// Convert non-string values to JSON
				if jsonBytes, err := json.Marshal(v); err == nil {
					dataMap[k] = string(jsonBytes)
				}
			}
		}
	}

	message := &messaging.Message{
		Token: token,
		Notification: &messaging.Notification{
			Title: payload.Title,
			Body:  payload.Body,
		},
		Data: dataMap,
		Android: &messaging.AndroidConfig{
			Priority: "high",
			Notification: &messaging.AndroidNotification{
				ChannelID: "witpeek_notifications", // App should create this channel
				Priority:  messaging.PriorityHigh,
			},
		},
		APNS: &messaging.APNSConfig{
			Payload: &messaging.APNSPayload{
				Aps: &messaging.Aps{
					Alert: &messaging.ApsAlert{
						Title: payload.Title,
						Body:  payload.Body,
					},
					Badge: nil, // Set badge count if needed
					Sound: "default",
				},
			},
		},
		Webpush: &messaging.WebpushConfig{
			Notification: &messaging.WebpushNotification{
				Title: payload.Title,
				Body:  payload.Body,
				Icon:  "/icon-192x192.png", // Customize as needed
			},
		},
	}

	response, err := f.client.Send(ctx, message)
	if err != nil {
		return &SendResult{
			Success:      false,
			ErrorMessage: err.Error(),
		}, err
	}

	return &SendResult{
		MessageID: response,
		Success:   true,
	}, nil
}

// SendToTokens sends a notification to multiple device tokens
func (f *FCMService) SendToTokens(ctx context.Context, tokens []string, payload NotificationPayload) (map[string]*SendResult, error) {
	if len(tokens) == 0 {
		return make(map[string]*SendResult), nil
	}

	// Convert custom data to string map for FCM
	dataMap := make(map[string]string)
	if payload.Data != nil {
		for k, v := range payload.Data {
			dataMap[k] = v
		}
	}

	// Add metadata
	dataMap["notification_type"] = string(payload.NotificationType)
	if payload.ReferenceID != "" {
		dataMap["reference_id"] = payload.ReferenceID
	}

	// Add custom data if provided
	if payload.CustomData != nil {
		for k, v := range payload.CustomData {
			if str, ok := v.(string); ok {
				dataMap[k] = str
			} else {
				// Convert non-string values to JSON
				if jsonBytes, err := json.Marshal(v); err == nil {
					dataMap[k] = string(jsonBytes)
				}
			}
		}
	}

	message := &messaging.MulticastMessage{
		Tokens: tokens,
		Notification: &messaging.Notification{
			Title: payload.Title,
			Body:  payload.Body,
		},
		Data: dataMap,
		Android: &messaging.AndroidConfig{
			Priority: "high",
			Notification: &messaging.AndroidNotification{
				ChannelID: "witpeek_notifications",
				Priority:  messaging.PriorityHigh,
			},
		},
		APNS: &messaging.APNSConfig{
			Payload: &messaging.APNSPayload{
				Aps: &messaging.Aps{
					Alert: &messaging.ApsAlert{
						Title: payload.Title,
						Body:  payload.Body,
					},
					Sound: "default",
				},
			},
		},
		Webpush: &messaging.WebpushConfig{
			Notification: &messaging.WebpushNotification{
				Title: payload.Title,
				Body:  payload.Body,
				Icon:  "/icon-192x192.png",
			},
		},
	}

	response, err := f.client.SendEachForMulticast(ctx, message)
	if err != nil {
		return nil, fmt.Errorf("failed to send multicast message: %w", err)
	}
	log.Printf("Multicast message sent: %d successful, %d failed", response.SuccessCount, response.FailureCount)
	log.Printf("Responses: %+v", response)

	for i, r := range response.Responses {
		token := tokens[i]
		if r.Success {
			log.Printf("✅ Sent to %s, message ID: %s", token, r.MessageID)
		} else {
			log.Printf("❌ Failed for %s, error: %v", token, r.Error)
		}
	}

	results := make(map[string]*SendResult)
	for i, result := range response.Responses {
		token := tokens[i]
		if result.Success {
			results[token] = &SendResult{
				MessageID: result.MessageID,
				Success:   true,
			}
		} else {
			results[token] = &SendResult{
				Success:      false,
				ErrorMessage: result.Error.Error(),
			}
		}
	}

	return results, nil
}

// ValidateToken checks if a device token is valid
func (f *FCMService) ValidateToken(ctx context.Context, token string) bool {
	// Create a minimal test message
	message := &messaging.Message{
		Token: token,
		Data: map[string]string{
			"test": "validation",
		},
	}

	// Try to validate the token by sending a dry run
	_, err := f.client.SendDryRun(ctx, message)
	return err == nil
}

// Shutdown gracefully shuts down the FCM service
func (f *FCMService) Shutdown() {
	log.Println("FCM Service shutdown completed")
}
