package server

import (
	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/config"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/router"
	twiliosender "github.com/witpeek/internal/twilio"

	"github.com/witpeek/internal/helpers/responses"
	"github.com/witpeek/internal/jsonlog"
)

// Newserver creates a new http server and setup routing
func NewServer(config config.Config, store db.Store, logger *jsonlog.Logger) (*deps.Dependencies, error) {
	app := fiber.New()
	tokenMaker, err := tokenizer.NewJWTMaker(config.AccessTokenSecret)
	twilioClient := twiliosender.NewClient(config.TwilioAccountSID, config.TwilioAuthToken, config.TwilioPhoneNumber)
	if err != nil {
		return nil, err
	}

	server := &deps.Dependencies{
		Store:      store,
		App:        app,
		Config:     config,
		Logger:     logger,
		TokenMaker: tokenMaker,
		Twilio:     twilioClient,
	}
	router.SetUpRoutes(server)
	responses.InjectLogger(logger)
	return server, nil

}

func Start(addr string, server *deps.Dependencies) error {
	return server.App.Listen(":" + addr)
}
