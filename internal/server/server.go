package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/redis/go-redis/v9"
	"github.com/witpeek/config"
	"github.com/witpeek/infra/cloudinary"
	getstream "github.com/witpeek/infra/get-stream"
	"github.com/witpeek/infra/mailer"
	"github.com/witpeek/infra/rabbitmq"
	redisx "github.com/witpeek/infra/redis"
	termiisender "github.com/witpeek/infra/termii"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/fcm"
	"github.com/witpeek/internal/geo"
	"github.com/witpeek/internal/router"
	"github.com/witpeek/internal/workers"

	jsonlog "github.com/witpeek/helpers/logger"
)

type Server struct {
	*deps.Dependencies
	multiWorkerManager       *workers.MultiWorkerManager
	cleanupScheduler         *workers.NotificationCleanupScheduler
	likesCountScheduler      *workers.LikesCountScheduler
	accountDeletionScheduler *workers.AccountDeletionScheduler
}

// NewServer connects to all external services, starts background workers and
// sets up routing.
func NewServer(config config.Config, store db.Store, logger *jsonlog.Logger) (*Server, error) {
	tokenMaker, err := tokenizer.NewJWTMaker(config.AccessTokenSecret)
	if err != nil {
		return nil, err
	}
	cld, err := cloudinary.SetUpCloudinary(config.CloudinaryCloudName, config.CloudinaryAPIKey, config.CloudinaryAPISecret)
	if err != nil {
		return nil, err
	}
	redisClient, err := redisx.NewRedisClient(config)
	if err != nil {
		return nil, fmt.Errorf("error connecting to Redis: %w", err)
	}

	// FCM is optional - the app runs without push notifications if it fails.
	fcmService, err := fcm.NewFCMService(config)
	if err != nil {
		logger.PrintError(fmt.Errorf("error initializing FCM service: %w", err), map[string]string{
			"config": "fcm",
		})
		logger.PrintInfo("FCM service disabled - push notifications will not work", map[string]string{
			"warning": "Check FCM configuration in environment variables",
		})
		fcmService = nil
	}

	getStreamClient, err := getstream.NewGetStreamClient(config.GetStreamAPIKey, config.GetStreamAPISecret)
	if err != nil {
		return nil, fmt.Errorf("error initializing GetStream client: %w", err)
	}

	termiiClient := termiisender.NewClient(config.TermiiApiKey, config.TermiiBaseUrl, config.TermiiSenderID)

	mailer, err := initMailer(config)
	if err != nil {
		return nil, err
	}

	// RabbitMQ is optional - background workers are disabled without it.
	var rabbitMQClient *rabbitmq.RabbitMQClient
	if config.RabbitMQURL != "" || config.RabbitMQUser != "" {
		rabbitMQClient, err = rabbitmq.NewRabbitMQClient(config)
		if err != nil {
			logger.PrintError(fmt.Errorf("error connecting to RabbitMQ: %w", err), map[string]string{
				"config": "rabbitmq",
			})
			rabbitMQClient = nil
		}
	} else {
		logger.PrintInfo("RabbitMQ not configured - background workers disabled", nil)
	}

	// Reverse geocoder used to resolve coordinates to a state code
	// (e.g. US-TX, NG-LA) for the local/national/international feeds. It calls a
	// lightweight HTTP API instead of loading a boundary dataset into memory,
	// so it stays well within small-instance memory limits, and caches results
	// in Redis keyed by rounded coordinates.
	var geoRedis *redis.Client
	if redisClient != nil {
		geoRedis = redisClient.Client
	}
	geocoder := geo.NewHTTPGeocoder(config.GeocoderBaseURL, config.GeocoderAPIKey, geoRedis)

	ctx, cancel := context.WithCancel(context.Background())
	server := &deps.Dependencies{
		Store: store,
		// Timeouts stop slow or idle clients from holding connections open
		// forever. Hijacked WebSocket connections are not subject to them.
		App: fiber.New(fiber.Config{
			// Strings from c.Params/c.Query/c.Get stay valid after the handler
			// returns, so they're safe to use in background goroutines
			// (fasthttp otherwise reuses the underlying buffers).
			Immutable:    true,
			ReadTimeout:  15 * time.Second,
			WriteTimeout: 30 * time.Second,
			IdleTimeout:  120 * time.Second,
		}),
		Config:          config,
		Logger:          logger,
		Cloudinary:      cld,
		TokenMaker:      tokenMaker,
		RedisClient:     redisClient,
		RabbitMQClient:  rabbitMQClient,
		Ctx:             ctx,
		Cancel:          cancel,
		FCMService:      fcmService,
		Termii:          termiiClient,
		GetStreamClient: getStreamClient,
		Mailer:          mailer,
		Geocoder:        geocoder,
	}

	multiWorkerManager := workers.NewDefaultMultiWorkerManager(server)
	if err := multiWorkerManager.StartAll(ctx); err != nil {
		cancel()
		return nil, fmt.Errorf("failed to start worker managers: %w", err)
	}

	cleanupScheduler := workers.NewNotificationCleanupScheduler(server)
	cleanupScheduler.Start()

	// Recalculates user likes counts every 20 minutes.
	likesCountScheduler := workers.NewLikesCountScheduler(server)
	likesCountScheduler.Start()

	// Permanently deletes accounts soft-deleted more than 2 years ago (daily).
	accountDeletionScheduler := workers.NewAccountDeletionScheduler(server)
	accountDeletionScheduler.Start()

	router.SetUpRoutes(server)

	return &Server{
		Dependencies:             server,
		multiWorkerManager:       multiWorkerManager,
		cleanupScheduler:         cleanupScheduler,
		likesCountScheduler:      likesCountScheduler,
		accountDeletionScheduler: accountDeletionScheduler,
	}, nil
}

func Start(addr string, server *Server) error {
	return server.App.Listen(":" + addr)
}

// Shutdown stops the server in dependency order: HTTP first so in-flight
// requests can still use Redis/RabbitMQ, then background work, then the
// connections everything else relies on.
func (s *Server) Shutdown(ctx context.Context) error {
	log.Println("🧹 Cleaning up resources...")

	var shutdownErr error
	if s.App != nil {
		if err := s.App.ShutdownWithContext(ctx); err != nil {
			s.Logger.PrintError(fmt.Errorf("error shutting down Fiber: %w", err), nil)
			shutdownErr = err
		}
	}

	s.cleanupScheduler.Stop()
	s.likesCountScheduler.Stop()
	s.accountDeletionScheduler.Stop()
	if err := s.multiWorkerManager.StopAll(); err != nil {
		s.Logger.PrintError(fmt.Errorf("error stopping worker managers: %w", err), nil)
	}

	// Cancel the shared context and wait for the goroutines tracked on
	// Dependencies.Wg (WebSocket hubs, OTP senders, etc.) to finish.
	s.Cancel()
	done := make(chan struct{})
	go func() {
		s.Wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		log.Println("✅ All goroutines stopped")
	case <-ctx.Done():
		log.Println("⚠️ Timeout waiting for goroutines to stop")
	}

	if s.RabbitMQClient != nil {
		if err := s.RabbitMQClient.Close(); err != nil {
			s.Logger.PrintError(fmt.Errorf("error closing RabbitMQ: %w", err), nil)
		}
	}
	if s.RedisClient != nil {
		if err := s.RedisClient.Close(); err != nil {
			s.Logger.PrintError(fmt.Errorf("error closing Redis: %w", err), nil)
		}
	}

	log.Println("✅ Cleanup complete")
	return shutdownErr
}

func initMailer(config config.Config) (*mailer.Mailer, error) {
	if config.MailgunApiKey == "" || config.MailgunDomain == "" || config.MailgunSender == "" {
		return nil, errors.New("mailer configuration missing: MailgunApiKey, MailgunDomain, and MailgunSender are required")
	}
	return mailer.NewMailer(config.MailgunApiKey, config.MailgunDomain, config.MailgunSender), nil
}

// ShutdownTimeout bounds how long a graceful shutdown may take.
const ShutdownTimeout = 10 * time.Second
