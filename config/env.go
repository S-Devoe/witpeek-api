package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	// Application configs
	AppPort string `env:"APP_PORT"`
	// Database configs
	DBName     string `env:"DB_NAME"`
	DBUser     string `env:"DB_USER"`
	DBPassword string `env:"DB_PASSWORD"`
	DBSource   string `env:"DB_SOURCE"`
	// Rate limiting configs
	LimiterRPS     int  `env:"LIMITER_RPS"`
	LimiterBurst   int  `env:"LIMITER_BURST"`
	LimiterEnabled bool `env:"LIMITER_ENABLED"`
	// Requests per minute per client IP across the API (generous: many mobile
	// users can share one carrier IP).
	RateLimitGlobalPerMin int `env:"RATE_LIMIT_GLOBAL_PER_MIN"`
	// Requests per minute per client IP on the public /auth routes.
	RateLimitAuthPerMin int `env:"RATE_LIMIT_AUTH_PER_MIN"`
	// OTP requests/verifications per email address per 10 minutes.
	RateLimitOTPPerEmail int `env:"RATE_LIMIT_OTP_PER_EMAIL"`
	// Comma-separated headers to read the client IP from, in order, when the
	// API is behind a proxy/CDN. The first X-Forwarded-For entry is used.
	RateLimitIPHeaders string `env:"RATE_LIMIT_IP_HEADERS"`
	// JWT Configs
	AccessTokenSecret string        `env:"ACCESS_TOKEN_SECRET"`
	AccessTokenTTL    time.Duration `env:"ACCESS_TOKEN_TTL"`
	RefreshTokenTTL   time.Duration `env:"REFRESH_TOKEN_TTL"`

	// Cloudinary
	CloudinaryCloudName string `env:"CLOUDINARY_CLOUD_NAME"`
	CloudinaryAPIKey    string `env:"CLOUDINARY_API_KEY"`
	CloudinaryAPISecret string `env:"CLOUDINARY_API_SECRET"`
	// UploadRestrictFormats signs allowed_formats into upload signatures.
	// Enable only once the app sends the returned "params" to Cloudinary.
	UploadRestrictFormats bool `env:"UPLOAD_RESTRICT_FORMATS"`

	// Redis
	RedisPassword string `env:"REDIS_PASSWORD"`
	RedisUsername string `env:"REDIS_USERNAME"`
	RedisAddress  string `env:"REDIS_ADDRESS"`

	// News API
	NewsApiURL string `env:"NEWS_API_URL"`
	NewsApiKey string `env:"NEWS_API_KEY"`

	// Reverse geocoding (coordinates -> country/state). Defaults to
	// BigDataCloud's free, key-less endpoint when unset. For production set
	// GeocoderBaseURL to the keyed server endpoint and GeocoderAPIKey to a free
	// BigDataCloud key (the key-less endpoint is blocked from cloud IPs).
	GeocoderBaseURL string `env:"GEOCODER_BASE_URL"`
	GeocoderAPIKey  string `env:"GEOCODER_API_KEY"`

	// Firebase Cloud Messaging (FCM)
	FCMProjectID             string `env:"FCM_PROJECT_ID"`
	FCMPrivateKeyID          string `env:"FCM_PRIVATE_KEY_ID"`
	FCMPrivateKey            string `env:"FCM_PRIVATE_KEY"`
	FCMClientEmail           string `env:"FCM_CLIENT_EMAIL"`
	FCMClientID              string `env:"FCM_CLIENT_ID"`
	FCMTokenURI              string `env:"FCM_TOKEN_URI"`
	FCMServiceAccountKeyFile string `env:"FCM_SERVICE_ACCOUNT_KEY"`
	FCMAuthUri               string `env:"FCM_AUTH_URI"`

	// GetStream
	GetStreamAPIKey    string `env:"GET_STREAM_API_KEY"`
	GetStreamAPISecret string `env:"GET_STREAM_API_SECRET"`

	// Termii
	TermiiApiKey   string `env:"TERMII_API_KEY"`
	TermiiBaseUrl  string `env:"TERMII_BASE_URL"`
	TermiiSenderID string `env:"TERMII_SENDER_ID"`

	// RabbitMQ
	RabbitMQURL      string `env:"RABBITMQ_URL"`
	RabbitMQUser     string `env:"RABBITMQ_USERNAME"`
	RabbitMQPassword string `env:"RABBITMQ_PASSWORD"`
	RabbitMQHost     string `env:"RABBITMQ_HOST"`
	RabbitMQPort     int    `env:"RABBITMQ_PORT"`

	// Mailgun Configs
	MailgunApiKey string `env:"MAILGUN_API_KEY"`
	MailgunDomain string `env:"MAILGUN_DOMAIN"`
	MailgunSender string `env:"MAILGUN_SENDER"`

	// Social sign-in (sign-in only). Comma-separated lists of accepted token
	// audiences, so every platform's client can sign in.
	GoogleClientIDs string `env:"GOOGLE_CLIENT_IDS"`
	AppleClientIDs  string `env:"APPLE_CLIENT_IDS"`
}

func LoadConfig() Config {

	err := godotenv.Load()
	if err != nil {
		log.Printf("Warning: .env file not loaded: %v", err)
	}

	return Config{
		// Application configs
		AppPort: getEnv("APP_PORT", "4000"),
		//Database configs
		DBName:     getEnv("DB_NAME", ""),
		DBUser:     getEnv("DB_USER", ""),
		DBPassword: getEnv("DB_PASSWORD", ""),
		DBSource:   getEnv("DB_SOURCE", ""),
		//Rate limiting configs
		LimiterRPS:            getEnvInt("LIMITER_RPS", 2),
		LimiterBurst:          getEnvInt("LIMITER_BURST", 4),
		RateLimitGlobalPerMin: getEnvInt("RATE_LIMIT_GLOBAL_PER_MIN", 600),
		RateLimitAuthPerMin:   getEnvInt("RATE_LIMIT_AUTH_PER_MIN", 30),
		RateLimitOTPPerEmail:  getEnvInt("RATE_LIMIT_OTP_PER_EMAIL", 10),
		RateLimitIPHeaders:    getEnv("RATE_LIMIT_IP_HEADERS", "CF-Connecting-IP,True-Client-IP,X-Forwarded-For"),
		LimiterEnabled:        getEnvBool("LIMITER_ENABLED", true),
		// Token Configs
		AccessTokenSecret: getEnv("ACCESS_TOKEN_SECRET", ""),
		AccessTokenTTL:    getEnvDuration("ACCESS_TOKEN_TTL", 24*time.Hour),
		RefreshTokenTTL:   getEnvDuration("REFRESH_TOKEN_TTL", 168*time.Hour),
		// Cloudinary configs
		CloudinaryCloudName:   getEnv("CLOUDINARY_CLOUD_NAME", ""),
		CloudinaryAPIKey:      getEnv("CLOUDINARY_API_KEY", ""),
		CloudinaryAPISecret:   getEnv("CLOUDINARY_API_SECRET", ""),
		UploadRestrictFormats: getEnvBool("UPLOAD_RESTRICT_FORMATS", false),
		// Redis configs
		RedisAddress:  getEnv("REDIS_ADDRESS", ""),
		RedisUsername: getEnv("REDIS_USERNAME", "default"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		// News API configs
		NewsApiURL: getEnv("NEWS_API_URL", "https://newsdata.io/api/1/latest"),
		NewsApiKey: getEnv("NEWS_API_KEY", ""),
		// Reverse geocoding config
		GeocoderBaseURL: getEnv("GEOCODER_BASE_URL", ""),
		GeocoderAPIKey:  getEnv("GEOCODER_API_KEY", ""),
		// FCM configs
		FCMProjectID:             getEnv("FCM_PROJECT_ID", ""),
		FCMPrivateKeyID:          getEnv("FCM_PRIVATE_KEY_ID", ""),
		FCMPrivateKey:            getEnv("FCM_PRIVATE_KEY", ""),
		FCMClientEmail:           getEnv("FCM_CLIENT_EMAIL", ""),
		FCMClientID:              getEnv("FCM_CLIENT_ID", ""),
		FCMTokenURI:              getEnv("FCM_TOKEN_URI", "https://oauth2.googleapis.com/token"),
		FCMServiceAccountKeyFile: getEnv("FCM_SERVICE_ACCOUNT_KEY", ""),
		FCMAuthUri:               getEnv("FCM_AUTH_URI", ""),
		// GetStream configs
		GetStreamAPIKey:    getEnv("GET_STREAM_API_KEY", ""),
		GetStreamAPISecret: getEnv("GET_STREAM_API_SECRET", ""),
		// Termii configs
		TermiiApiKey:   getEnv("TERMII_API_KEY", ""),
		TermiiBaseUrl:  getEnv("TERMII_BASE_URL", ""),
		TermiiSenderID: getEnv("TERMII_SENDER_ID", "Witpeek"),
		// RabbitMQ configs
		RabbitMQURL:      getEnv("RABBITMQ_URL", ""),
		RabbitMQUser:     getEnv("RABBITMQ_USERNAME", ""),
		RabbitMQPassword: getEnv("RABBITMQ_PASSWORD", ""),
		RabbitMQHost:     getEnv("RABBITMQ_HOST", ""),
		RabbitMQPort:     getEnvInt("RABBITMQ_PORT", 5672),
		// Mailgun configs
		MailgunDomain: getEnv("MAILGUN_DOMAIN", ""),
		MailgunApiKey: getEnv("MAILGUN_API_KEY", ""),
		MailgunSender: getEnv("MAILGUN_SENDER", ""),
		// Social sign-in configs
		GoogleClientIDs: getEnv("GOOGLE_CLIENT_IDS", ""),
		AppleClientIDs:  getEnv("APPLE_CLIENT_IDS", ""),
	}

}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	// Load the environment variable value
	val := getEnv(key, fmt.Sprintf("%d", fallback))

	// Try to convert it to an integer
	intVal, err := strconv.Atoi(val)
	if err != nil {
		log.Printf("Warning: Invalid value for %s, using fallback %d", key, fallback)
		return fallback
	}

	return intVal
}

func getEnvBool(key string, fallback bool) bool {
	val := getEnv(key, fmt.Sprintf("%v", fallback))

	boolVal, err := strconv.ParseBool(val)
	if err != nil {
		log.Printf("Warning: Invalid value for %s, using fallback %v", key, fallback)
		return fallback
	}

	return boolVal
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	val := getEnv(key, fallback.String())

	duration, err := time.ParseDuration(val)
	if err != nil {
		log.Printf("Warning: Invalid value for %s, using fallback %v", key, fallback)
		return fallback
	}

	return duration
}
