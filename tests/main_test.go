package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/oklog/ulid"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/config"
	"github.com/witpeek/helpers"
	jsonlog "github.com/witpeek/helpers/logger"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/infra/rabbitmq"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	mockdb "github.com/witpeek/internal/db/mock"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/middleware"
	"go.uber.org/mock/gomock"
)

// init injects the logger into the responses package for tests
func init() {
	logger := jsonlog.New(io.Discard, jsonlog.LevelOff)
	responses.InjectLogger(logger)
}

// Phone number generation helpers
var (
	phoneCounter int64 = 0
)

// TestCountry holds country dial code information for testing
type TestCountry struct {
	DialCode  string
	Country   string
	PhoneBase string // Base phone number format for the country
	PhoneLen  int    // Expected length of phone number
}

// testCountries is a list of valid countries for phone number generation
// Using realistic phone number formats that pass validation
var testCountries = []TestCountry{
	{"+1", "US", "202555", 10},    // US: 202-555-XXXX (reserved for testing)
	{"+44", "UK", "207946", 10},   // UK: 020 7946 XXXX (reserved for testing)
	{"+234", "NG", "8030000", 10}, // NG: 0803 000 XXXX
	{"+91", "IN", "9876500", 10},  // IN: 98765 XXXXX
	{"+61", "AU", "491570", 9},    // AU: 0491 570 XXX
}

// RandomPhoneNumber generates a unique, valid phone number for testing
func RandomPhoneNumber() (phoneNumber, countryDialCode, fullPhoneNumber, country string) {
	counter := atomic.AddInt64(&phoneCounter, 1)

	// Rotate through country list based on counter
	idx := counter % int64(len(testCountries))
	selected := testCountries[idx]

	// Generate a unique phone number by appending counter digits
	remaining := selected.PhoneLen - len(selected.PhoneBase)
	format := fmt.Sprintf("%%s%%0%dd", remaining)
	phoneNumber = fmt.Sprintf(format, selected.PhoneBase, counter%int64(pow10(remaining)))

	countryDialCode = selected.DialCode
	fullPhoneNumber = countryDialCode + phoneNumber
	country = selected.Country

	return phoneNumber, countryDialCode, fullPhoneNumber, country
}

// pow10 returns 10^n
func pow10(n int) int {
	result := 1
	for i := 0; i < n; i++ {
		result *= 10
	}
	return result
}

// PhoneNumberData holds generated phone number data
type PhoneNumberData struct {
	PhoneNumber     string
	CountryDialCode string
	FullPhoneNumber string
	Country         string
}

// GeneratePhoneNumber returns phone number data as a struct
func GeneratePhoneNumber() PhoneNumberData {
	phone, dialCode, fullPhone, country := RandomPhoneNumber()
	return PhoneNumberData{
		PhoneNumber:     phone,
		CountryDialCode: dialCode,
		FullPhoneNumber: fullPhone,
		Country:         country,
	}
}

func GenerateEmailAddress() string {
	email := helpers.GenerateRandomEmail()
	return email
}

// TestSuite provides a common test structure for all tests
type TestSuite struct {
	T              *testing.T
	Controller     *gomock.Controller
	MockStore      *mockdb.MockStore
	App            *fiber.App
	TokenMaker     tokenizer.Maker
	RedisClient    *redisx.RedisClient
	RabbitMQClient *rabbitmq.RabbitMQClient
	Config         config.Config
	Logger         *jsonlog.Logger
	Ctx            context.Context
	Cancel         context.CancelFunc
}

// getTestConfig returns a config for testing
func getTestConfig() config.Config {
	return config.Config{
		// Redis config
		RedisAddress:  getEnvOrDefault("TEST_REDIS_ADDRESS", "localhost:6379"),
		RedisPassword: getEnvOrDefault("TEST_REDIS_PASSWORD", ""),
		RedisUsername: getEnvOrDefault("TEST_REDIS_USERNAME", ""),
		// RabbitMQ config
		RabbitMQHost:     getEnvOrDefault("RABBITMQ_HOST", "localhost"),
		RabbitMQPort:     getEnvIntOrDefault("RABBITMQ_PORT", 5672),
		RabbitMQUser:     getEnvOrDefault("RABBITMQ_USERNAME", "guest"),
		RabbitMQPassword: getEnvOrDefault("RABBITMQ_PASSWORD", "guest"),
		// Token config
		AccessTokenTTL:    time.Hour,
		AccessTokenSecret: "12345678901234567890123456789012",
	}
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvIntOrDefault(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		var intVal int
		fmt.Sscanf(value, "%d", &intVal)
		if intVal > 0 {
			return intVal
		}
	}
	return defaultValue
}

// NewTestSuite creates a new test suite with fresh mocks
func NewTestSuite(t *testing.T) *TestSuite {
	ctrl := gomock.NewController(t)
	mockStore := mockdb.NewMockStore(ctrl)
	app := fiber.New()
	cfg := getTestConfig()
	ctx, cancel := context.WithCancel(context.Background())

	// Create a real JWT token maker with a test secret key
	tokenMaker, err := tokenizer.NewJWTMaker(cfg.AccessTokenSecret)
	require.NoError(t, err)

	// Create logger
	logger := jsonlog.New(os.Stdout, jsonlog.LevelInfo)

	// Try to connect to Redis (optional - tests can run without it)
	var redisClient *redisx.RedisClient
	redisClient, _ = redisx.NewRedisClient(cfg)

	// Try to connect to RabbitMQ (optional - tests can run without it)
	var rabbitMQClient *rabbitmq.RabbitMQClient
	rabbitMQClient, _ = rabbitmq.NewRabbitMQClient(cfg)

	return &TestSuite{
		T:              t,
		Controller:     ctrl,
		MockStore:      mockStore,
		App:            app,
		TokenMaker:     tokenMaker,
		RedisClient:    redisClient,
		RabbitMQClient: rabbitMQClient,
		Config:         cfg,
		Logger:         logger,
		Ctx:            ctx,
		Cancel:         cancel,
	}
}

// Cleanup finishes the mock controller and closes connections
func (ts *TestSuite) Cleanup() {
	ts.Controller.Finish()
	ts.Cancel()
	if ts.RedisClient != nil {
		ts.RedisClient.Close()
	}
	if ts.RabbitMQClient != nil {
		ts.RabbitMQClient.Close()
	}
}

// GetDeps returns a Dependencies struct for handlers
func (ts *TestSuite) GetDeps() *deps.Dependencies {
	return &deps.Dependencies{
		Store:          ts.MockStore,
		TokenMaker:     ts.TokenMaker,
		Logger:         ts.Logger,
		Config:         ts.Config,
		RedisClient:    ts.RedisClient,
		RabbitMQClient: ts.RabbitMQClient,
		Ctx:            ts.Ctx,
		Wg:             sync.WaitGroup{},
	}
}

// CreateToken creates a valid JWT token for testing
func (ts *TestSuite) CreateToken(userID string) string {
	token, _, err := ts.TokenMaker.CreateToken(userID, time.Hour)
	require.NoError(ts.T, err)
	return token
}

// TestResponse wraps http.Response with additional helpers
type TestResponse struct {
	*http.Response
	Code int // Alias for StatusCode for backward compatibility
	Body *bytes.Buffer
}

// MakeRequest makes an HTTP request to the test app and returns *TestResponse
func (ts *TestSuite) MakeRequest(method, url string, body interface{}) *TestResponse {
	var bodyReader io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		require.NoError(ts.T, err)
		bodyReader = bytes.NewReader(jsonBody)
	}

	req := httptest.NewRequest(method, url, bodyReader)
	req.Header.Set("Content-Type", "application/json")

	resp, err := ts.App.Test(req)
	require.NoError(ts.T, err)

	// Read body for potential inspection
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(ts.T, err)
	resp.Body.Close()

	return &TestResponse{
		Response: resp,
		Code:     resp.StatusCode,
		Body:     bytes.NewBuffer(respBody),
	}
}

// MakeAuthenticatedRequest makes an HTTP request with Authorization header
func (ts *TestSuite) MakeAuthenticatedRequest(method, url string, body interface{}, token string) *TestResponse {
	var bodyReader io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		require.NoError(ts.T, err)
		bodyReader = bytes.NewReader(jsonBody)
	}

	req := httptest.NewRequest(method, url, bodyReader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := ts.App.Test(req)
	require.NoError(ts.T, err)

	// Read body for potential inspection
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(ts.T, err)
	resp.Body.Close()

	return &TestResponse{
		Response: resp,
		Code:     resp.StatusCode,
		Body:     bytes.NewBuffer(respBody),
	}
}

// AuthMiddlewareForTest creates a test auth middleware that injects the payload
func (ts *TestSuite) AuthMiddlewareForTest() fiber.Handler {
	return middleware.AuthMiddleware(ts.TokenMaker)
}

// RequireRedis skips the test if Redis is not available
func (ts *TestSuite) RequireRedis() {
	if ts.RedisClient == nil {
		ts.T.Skip("Redis not available, skipping test")
	}
}

// RequireRabbitMQ skips the test if RabbitMQ is not available
func (ts *TestSuite) RequireRabbitMQ() {
	if ts.RabbitMQClient == nil {
		ts.T.Skip("RabbitMQ not available, skipping test")
	}
}

// RequireInfrastructure skips the test if Redis or RabbitMQ is not available
func (ts *TestSuite) RequireInfrastructure() {
	ts.RequireRedis()
	ts.RequireRabbitMQ()
}

// newTestLogger creates a logger for tests (for backward compatibility with old tests)
func newTestLogger() *jsonlog.Logger {
	return jsonlog.New(io.Discard, jsonlog.LevelOff)
}

// RandomULID generates a random ULID string for testing
func RandomULID() string {
	id, _ := helpers.GenerateULID()
	return id.String()
}

// RandomUser creates a random user for testing
func RandomUser() db.User {
	id := RandomULID()
	phone := GeneratePhoneNumber()
	return db.User{
		ID:                id,
		PhoneNumber:       phone.PhoneNumber,
		CountryDialCode:   phone.CountryDialCode,
		Country:           phone.Country,
		FullPhoneNumber:   phone.FullPhoneNumber,
		IsAccountVerified: false,
		IsSuspended:       false,
		LocationEnabled:   false,
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}
}

// RandomVerifiedUser creates a random verified user for testing
func RandomVerifiedUser() db.User {
	user := RandomUser()
	user.IsAccountVerified = true
	user.Name = pgtype.Text{String: "Test User", Valid: true}
	user.Email = pgtype.Text{String: "test@example.com", Valid: true}
	user.Username = pgtype.Text{String: "testuser", Valid: true}
	user.FirstName = pgtype.Text{String: "Test", Valid: true}
	user.LastName = pgtype.Text{String: "User", Valid: true}
	return user
}

// RandomPost creates a random post for testing
func RandomPost() db.Post {
	id := RandomULID()
	authorId := RandomULID()
	return db.Post{
		ID:            id,
		AuthorID:      authorId,
		Content:       pgtype.Text{String: "Test post content", Valid: true},
		PostType:      db.PostLocationTypeLocal,
		LocationCode:  "US-NY",
		LikesCount:    0,
		CommentsCount: 0,
		ViewsCount:    0,
		IsPinned:      false,
		IsEdited:      false,
		CreatedAt:     time.Now(),
	}
}

// RandomComment creates a random comment for testing
func RandomComment() db.Comment {
	id := RandomULID()
	postId := RandomULID()
	authorId := RandomULID()
	return db.Comment{
		ID:         id,
		PostID:     postId,
		AuthorID:   authorId,
		Content:    "Test comment content",
		LikesCount: 0,
		IsEdited:   false,
		CreatedAt:  time.Now(),
	}
}

// RandomChat creates a random chat for testing
func RandomChat() db.Chat {
	id := RandomULID()
	return db.Chat{
		ID:        id,
		Type:      "personal",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

// RandomMessage creates a random chat message for testing
func RandomMessage() db.Message {
	id := RandomULID()
	chatId := RandomULID()
	senderId := RandomULID()
	return db.Message{
		ID:          id,
		ChatID:      chatId,
		SenderID:    senderId,
		Content:     pgtype.Text{String: "Test message", Valid: true},
		MessageType: db.MTypeText,
		IsEdited:    false,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
}

// RandomNotification creates a random notification for testing
func RandomNotification() db.Notification {
	id := RandomULID()
	userId := RandomULID()
	return db.Notification{
		ID:               id,
		UserID:           userId,
		Title:            "Test Notification",
		Body:             "Test notification body",
		NotificationType: db.NotificationTypeSystem,
		IsRead:           false,
		CreatedAt:        time.Now(),
	}
}

// RandomLiveStream creates a random livestream for testing
func RandomLiveStream() db.LiveStream {
	id := RandomULID()
	hostId := RandomULID()
	return db.LiveStream{
		ID:              id,
		HostID:          hostId,
		StreamID:        RandomULID(),
		RoomID:          RandomULID(),
		Status:          db.LiveStreamStatusLive,
		LocationCode:    "US-NY",
		ViewerCount:     0,
		PeakViewerCount: 0,
		TotalViews:      0,
		CommentCount:    0,
		IsPublic:        true,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}
}

// RandomFollow creates a random follow relationship
func RandomFollow() db.Follow {
	id := RandomULID()
	followerId := RandomULID()
	followedId := RandomULID()
	return db.Follow{
		ID:         id,
		FollowerID: followerId,
		FollowedID: followedId,
		CreatedAt:  time.Now(),
	}
}

// StringPtr helper for creating string pointers
func StringPtr(s string) *string {
	return &s
}

// Int32Ptr helper for creating int32 pointers
func Int32Ptr(i int32) *int32 {
	return &i
}

// BoolPtr helper for creating bool pointers
func BoolPtr(b bool) *bool {
	return &b
}

// ParseULID parses a ULID string, returning ulid.ULID
func ParseULID(s string) ulid.ULID {
	id, _ := ulid.Parse(s)
	return id
}
