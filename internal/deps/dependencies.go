package deps

import (
	"context"
	"sync"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/config"
	jsonlog "github.com/witpeek/helpers/logger"
	"github.com/witpeek/infra/cloudinary"
	getstream "github.com/witpeek/infra/get-stream"
	redisx "github.com/witpeek/infra/redis"
	termiisender "github.com/witpeek/infra/termii"
	twiliosender "github.com/witpeek/infra/twilio"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/fcm"
)

type Dependencies struct {
	App             *fiber.App
	Store           db.Store
	Config          config.Config
	Logger          *jsonlog.Logger
	Wg              sync.WaitGroup
	TokenMaker      tokenizer.Maker
	Twilio          *twiliosender.Client
	Cloudinary      *cloudinary.Cloudinary
	RedisClient     *redisx.RedisClient
	Ctx             context.Context
	Cancel          context.CancelFunc
	FCMService      *fcm.FCMService
	GetStreamClient *getstream.GetStreamClient
	Termii          *termiisender.Client
}
