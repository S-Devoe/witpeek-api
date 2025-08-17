package deps

import (
	"sync"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/witpeek/config"
	jsonlog "github.com/witpeek/helpers/logger"
	"github.com/witpeek/infra/cloudinary"
	twiliosender "github.com/witpeek/infra/twilio"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
)

type Dependencies struct {
	App         *fiber.App
	Store       db.Store
	Config      config.Config
	Logger      *jsonlog.Logger
	Wg          sync.WaitGroup
	TokenMaker  tokenizer.Maker
	Twilio      *twiliosender.Client
	Cloudinary  *cloudinary.Cloudinary
	RedisClient *redis.Client
}
