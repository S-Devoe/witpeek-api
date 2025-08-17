package server

import (
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/config"
	"github.com/witpeek/infra/cloudinary"
	"github.com/witpeek/infra/redis"
	twiliosender "github.com/witpeek/infra/twilio"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/router"

	jsonlog "github.com/witpeek/helpers/logger"
	"github.com/witpeek/helpers/responses"
)

// Newserver creates a new http server and setup routing
func NewServer(config config.Config, store db.Store, logger *jsonlog.Logger) (*deps.Dependencies, error) {
	app := fiber.New()
	tokenMaker, err := tokenizer.NewJWTMaker(config.AccessTokenSecret)
	if err != nil {
		return nil, err
	}
	twilioClient := twiliosender.NewClient(config.TwilioAccountSID, config.TwilioAuthToken, config.TwilioPhoneNumber)
	cld, err := cloudinary.SetUpCloudinary(config.CloudinaryCloudName, config.CloudinaryAPIKey, config.CloudinaryAPISecret)
	if err != nil {
		return nil, err
	}
	redisClient, err := redis.NewRedisClient(config)
	if err != nil {
		logger.PrintError(fmt.Errorf("error connecting to Redis: %w", err), map[string]string{
			"config": "redis",
			"error":  err.Error(),
		})
		return nil, err
	}

	server := &deps.Dependencies{
		Store:       store,
		App:         app,
		Config:      config,
		Logger:      logger,
		Cloudinary:  cld,
		TokenMaker:  tokenMaker,
		Twilio:      twilioClient,
		RedisClient: redisClient,
	}
	router.SetUpRoutes(server)
	responses.InjectLogger(logger)
	return server, nil

}

func Start(addr string, server *deps.Dependencies) error {
	return server.App.Listen(":" + addr)
}
