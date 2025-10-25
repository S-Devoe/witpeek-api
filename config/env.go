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
	// JWT Configs
	AccessTokenSecret string        `env:"ACCESS_TOKEN_SECRET"`
	AccessTokenTTL    time.Duration `env:"ACCESS_TOKEN_TTL"`
	RefreshTokenTTL   time.Duration `env:"REFRESH_TOKEN_TTL"`
	// Twilio
	TwilioAccountSID  string `env:"TWILIO_ACCOUNT_SID"`
	TwilioAuthToken   string `env:"TWILIO_AUTH_TOKEN"`
	TwilioPhoneNumber string `env:"TWILIO_PHONE_NUMBER"`

	// Cloudinary
	CloudinaryCloudName string `env:"CLOUDINARY_CLOUD_NAME"`
	CloudinaryAPIKey    string `env:"CLOUDINARY_API_KEY"`
	CloudinaryAPISecret string `env:"CLOUDINARY_API_SECRET"`

	// Redis
	RedisPassword string `env:"REDIS_PASSWORD"`
	RedisUsername string `env:"REDIS_USERNAME"`
	RedisAddress  string `env:"REDIS_ADDRESS"`

	// News API
	NewsApiURL string `env:"NEWS_API_URL"`
	NewsApiKey string `env:"NEWS_API_KEY"`

	// Firebase Cloud Messaging (FCM)
	FCMProjectID             string `env:"FCM_PROJECT_ID"`          // Firebase project ID
	FCMPrivateKeyID          string `env:"FCM_PRIVATE_KEY_ID"`      // Private key ID from service account
	FCMPrivateKey            string `env:"FCM_PRIVATE_KEY"`         // Private key from service account (PEM format)
	FCMClientEmail           string `env:"FCM_CLIENT_EMAIL"`        // Client email from service account
	FCMClientID              string `env:"FCM_CLIENT_ID"`           // Client ID from service account
	FCMTokenURI              string `env:"FCM_TOKEN_URI"`           // Token URI (usually https://oauth2.googleapis.com/token)
	FCMServiceAccountKeyFile string `env:"FCM_SERVICE_ACCOUNT_KEY"` // Path to service account JSON file (alternative to individual fields)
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
		LimiterRPS:     getEnvInt("LIMITER_RPS", 2),
		LimiterBurst:   getEnvInt("LIMITER_BURST", 4),
		LimiterEnabled: getEnvBool("LIMITER_ENABLED", true),
		// Token Configs
		AccessTokenSecret: getEnv("ACCESS_TOKEN_SECRET", ""),
		AccessTokenTTL:    getEnvDuration("ACCESS_TOKEN_TTL", 24*time.Hour),
		RefreshTokenTTL:   getEnvDuration("REFRESH_TOKEN_TTL", 168*time.Hour),
		// Twilio configs
		TwilioAccountSID:  getEnv("TWILIO_ACCOUNT_SID", ""),
		TwilioAuthToken:   getEnv("TWILIO_AUTH_TOKEN", ""),
		TwilioPhoneNumber: getEnv("TWILIO_PHONE_NUMBER", ""),
		// Cloudinary configs
		CloudinaryCloudName: getEnv("CLOUDINARY_CLOUD_NAME", ""),
		CloudinaryAPIKey:    getEnv("CLOUDINARY_API_KEY", ""),
		CloudinaryAPISecret: getEnv("CLOUDINARY_API_SECRET", ""),
		// Redis configs
		RedisAddress:  getEnv("REDIS_ADDRESS", ""),
		RedisUsername: getEnv("REDIS_USERNAME", "default"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		// News API configs
		NewsApiURL: getEnv("NEWS_API_URL", "https://newsdata.io/api/1/latest"),
		NewsApiKey: getEnv("NEWS_API_KEY", ""),
		// FCM configs
		FCMProjectID:             getEnv("FCM_PROJECT_ID", ""),                                              // TODO: Set your Firebase project ID
		FCMPrivateKeyID:          getEnv("FCM_PRIVATE_KEY_ID", ""),                                          // TODO: Set from Firebase service account
		FCMPrivateKey:            getEnv("FCM_PRIVATE_KEY", ""),                                             // TODO: Set from Firebase service account (PEM format)
		FCMClientEmail:           getEnv("FCM_CLIENT_EMAIL", ""),                                            // TODO: Set from Firebase service account
		FCMClientID:              getEnv("FCM_CLIENT_ID", ""),                                               // TODO: Set from Firebase service account
		FCMTokenURI:              getEnv("FCM_TOKEN_URI", "https://oauth2.googleapis.com/token"),            // Default OAuth2 token URI
		FCMServiceAccountKeyFile: getEnv("FCM_SERVICE_ACCOUNT_KEY", "config/firebase-service-account.json"), // TODO: Path to Firebase service account JSON file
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
