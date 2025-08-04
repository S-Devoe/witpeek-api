package deps

import (
	"sync"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/config"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/cloudinary"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/jsonlog"
	twiliosender "github.com/witpeek/internal/twilio"
)

type Dependencies struct {
	App        *fiber.App
	Store      db.Store
	Config     config.Config
	Logger     *jsonlog.Logger
	Wg         sync.WaitGroup
	TokenMaker tokenizer.Maker
	Twilio     *twiliosender.Client
	Cloudinary *cloudinary.Cloudinary
}
