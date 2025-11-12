package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/config"
	"github.com/witpeek/helpers"
	jsonlog "github.com/witpeek/helpers/logger"
	"github.com/witpeek/infra/cloudinary"
	getstream "github.com/witpeek/infra/get-stream"
	redisx "github.com/witpeek/infra/redis"
	twiliosender "github.com/witpeek/infra/twilio"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/router"
)

var testDeps *deps.Dependencies
var userCounter int64 // Global counter for unique phone numbers

// Helper function to get environment variable with fallback
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getTestDBSource() string {
	// Get database configuration from environment variables
	dbUser := os.Getenv("DB_USER")
	if dbUser == "" {
		dbUser = "deevoe" // fallback for local development
	}

	dbPassword := os.Getenv("DB_PASSWORD")
	if dbPassword == "" {
		dbPassword = "deevoe1234" // fallback for local development
	}

	dbHost := os.Getenv("DB_HOST")
	if dbHost == "" {
		dbHost = "localhost" // fallback for local development
	}

	dbPort := os.Getenv("DB_PORT")
	if dbPort == "" {
		dbPort = "5432" // fallback for local development
	}

	dbName := os.Getenv("DB_NAME")
	if dbName == "" {
		dbName = "witpeek" // fallback for local development
	}

	sslMode := os.Getenv("DB_SSL_MODE")
	if sslMode == "" {
		sslMode = "disable" // fallback for local development
	}

	return fmt.Sprintf("postgresql://%s:%s@%s:%s/%s?sslmode=%s",
		dbUser, dbPassword, dbHost, dbPort, dbName, sslMode)
}

func TestMain(m *testing.M) {
	// Get database source from environment
	testDBSource := getTestDBSource()

	// Load test configuration
	cfg := config.Config{
		DBSource:           testDBSource,
		AppPort:            getEnvOrDefault("APP_PORT", "4001"),
		AccessTokenSecret:  getEnvOrDefault("ACCESS_TOKEN_SECRET", "test_secret_key_32_chars_long_12345"),
		AccessTokenTTL:     time.Hour,
		RefreshTokenTTL:    time.Hour * 24,
		TwilioAccountSID:   getEnvOrDefault("TWILIO_ACCOUNT_SID", "test_sid"),
		TwilioAuthToken:    getEnvOrDefault("TWILIO_AUTH_TOKEN", "test_token"),
		TwilioPhoneNumber:  getEnvOrDefault("TWILIO_PHONE_NUMBER", "+1234567890"),
		RedisAddress:       getEnvOrDefault("REDIS_ADDRESS", "localhost:6379"),
		RedisPassword:      getEnvOrDefault("REDIS_PASSWORD", ""),
		RedisUsername:      getEnvOrDefault("REDIS_USERNAME", ""),
		GetStreamAPIKey:    getEnvOrDefault("GET_STREAM_API_KEY", "test_get_stream_key"),
		GetStreamAPISecret: getEnvOrDefault("GET_STREAM_API_SECRET", "test_get_stream_secret"),
	}

	// Create database connection pool
	connPool, err := pgxpool.New(context.Background(), testDBSource)
	if err != nil {
		log.Fatal("cannot connect to test db: ", err)
	}
	defer connPool.Close()

	// Create test dependencies
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": err.Error(),
			})
		},
	})

	store := db.NewStore(connPool)
	logger := jsonlog.New(os.Stdout, jsonlog.LevelInfo)

	tokenMaker, err := tokenizer.NewJWTMaker(cfg.AccessTokenSecret)
	if err != nil {
		log.Fatal("cannot create token maker: ", err)
	}

	twilioClient := twiliosender.NewClient(cfg.TwilioAccountSID, cfg.TwilioAuthToken, cfg.TwilioPhoneNumber)

	// Initialize Cloudinary properly for tests
	cloudinaryClient, err := cloudinary.SetUpCloudinary(
		getEnvOrDefault("CLOUDINARY_CLOUD_NAME", "test_cloud"),
		getEnvOrDefault("CLOUDINARY_API_KEY", "test_api_key"),
		getEnvOrDefault("CLOUDINARY_API_SECRET", "test_api_secret"),
	)
	if err != nil {
		log.Fatal("cannot create cloudinary client: ", err)
	}

	// Initialize Redis client for tests using the same pattern as main application
	redisClient, err := redisx.NewRedisClient(cfg)
	if err != nil {
		log.Printf("Warning: Redis connection failed, tests may fail if Redis operations are required: %v", err)
		// Create a nil client to prevent crashes, but tests requiring Redis will fail
		redisClient = nil
	}

	// Initialize GetStream client for tests
	getStreamClient, err := getstream.NewGetStreamClient(cfg.GetStreamAPIKey, cfg.GetStreamAPISecret)
	if err != nil {
		log.Printf("Warning: GetStream initialization failed, livestream tests may fail: %v", err)
		// Create a nil client to prevent crashes, but livestream tests may fail
		getStreamClient = nil
	}

	// Create context and cancel function for test lifecycle
	ctx, cancel := context.WithCancel(context.Background())

	testDeps = &deps.Dependencies{
		App:             app,
		Store:           store,
		Config:          cfg,
		Logger:          logger,
		Wg:              sync.WaitGroup{}, // Initialize WaitGroup for goroutines
		TokenMaker:      tokenMaker,
		Twilio:          twilioClient,
		Cloudinary:      cloudinaryClient,
		RedisClient:     redisClient,
		GetStreamClient: getStreamClient,
		Ctx:             ctx,
		Cancel:          cancel,
	}

	// Set up routes
	router.SetUpRoutes(testDeps)

	// Run tests
	code := m.Run()

	// Cleanup: Cancel context and wait for goroutines to finish
	if testDeps.Cancel != nil {
		testDeps.Cancel()
	}

	// Give goroutines some time to finish gracefully
	done := make(chan struct{})
	go func() {
		testDeps.Wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// All goroutines finished
	case <-time.After(2 * time.Second):
		// Timeout waiting for goroutines
		log.Println("Warning: Some goroutines may not have finished properly")
	}

	os.Exit(code)
}

// Helper function to create test user
func createTestUser(t *testing.T) db.User {
	userId, err := helpers.GenerateULID()
	require.NoError(t, err)

	// Generate a truly unique phone number using atomic counter + timestamp
	counter := atomic.AddInt64(&userCounter, 1)
	now := time.Now().UnixNano()
	uniqueID := (counter * 1000000) + (now % 1000000)
	suffix := uniqueID % 10000000 // Ensure we get exactly 7 digits
	phoneNumber := fmt.Sprintf("910%07d", suffix)

	user, err := testDeps.Store.CreateUserPartial(context.Background(), db.CreateUserPartialParams{
		ID:              userId.String(),
		PhoneNumber:     phoneNumber,
		CountryDialCode: "+1",
		Country:         "US",
	})
	require.NoError(t, err)
	return user
}

// Helper function to create test user with specific index
func createTestUserWithIndex(t *testing.T, index int) db.User {
	userId, err := helpers.GenerateULID()
	require.NoError(t, err)

	now := time.Now().Unix()
	offset := (now % 1000000) * 1000
	phoneNumber := fmt.Sprintf("917%07d", offset+int64(index)) // Start from a timestamp-based offset

	user, err := testDeps.Store.CreateUserPartial(context.Background(), db.CreateUserPartialParams{
		ID:              userId.String(),
		PhoneNumber:     phoneNumber,
		CountryDialCode: "+1",
		Country:         "US",
	})
	require.NoError(t, err)
	return user
}

// Helper function to create verified test user with specific index
func createVerifiedTestUserWithIndex(t *testing.T, index int) db.VerifyUserByPhoneNumberRow {
	user := createTestUserWithIndex(t, index)
	verifiedUser, err := testDeps.Store.VerifyUserByPhoneNumber(context.Background(), user.FullPhoneNumber)
	require.NoError(t, err)
	return verifiedUser
}

// Helper function to create verified test user
func createVerifiedTestUser(t *testing.T) db.VerifyUserByPhoneNumberRow {
	user := createTestUser(t)
	verifiedUser, err := testDeps.Store.VerifyUserByPhoneNumber(context.Background(), user.FullPhoneNumber)
	require.NoError(t, err)
	return verifiedUser
}

// Helper function to create test token
func createTestToken(t *testing.T, userID string, duration time.Duration) string {
	token, _, err := testDeps.TokenMaker.CreateToken(userID, duration)
	require.NoError(t, err)
	return token
}

// Helper function to make HTTP request with token
func makeAuthenticatedRequest(t *testing.T, method, path string, body interface{}, userID string) (*http.Response, []byte) {
	token := createTestToken(t, userID, time.Hour)
	return makeRequestWithAuth(t, method, path, body, token)
}

// Helper function to make HTTP request with auth token
func makeRequestWithAuth(t *testing.T, method, path string, body interface{}, token string) (*http.Response, []byte) {
	var jsonBody []byte
	var err error
	if body != nil {
		jsonBody, err = json.Marshal(body)
		require.NoError(t, err)
	}

	req, err := http.NewRequest(method, path, nil)
	if jsonBody != nil {
		req, err = http.NewRequest(method, path, nil)
		req.Header.Set("Content-Type", "application/json")
	}
	require.NoError(t, err)

	if token != "" {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
	}

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)

	responseBody := make([]byte, resp.ContentLength)
	_, err = resp.Body.Read(responseBody)
	if err != nil && err.Error() != "EOF" {
		require.NoError(t, err)
	}

	return resp, responseBody
}

// Helper function to make HTTP request without auth
func makeRequest(t *testing.T, method, path string, body interface{}) (*http.Response, []byte) {
	return makeRequestWithAuth(t, method, path, body, "")
}

// Helper function to clean up test data
func cleanupTestData(t *testing.T) {
	// Note: Since we can't access the underlying db connection directly from the Store interface,
	// we'll use a more targeted cleanup approach or skip this for now
	// Typically you'd clean up specific test data after each test rather than all data
}
