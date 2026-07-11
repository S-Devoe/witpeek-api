package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/config"
	"github.com/witpeek/infra/cloudinary"
	getstream "github.com/witpeek/infra/get-stream"
	"github.com/witpeek/infra/mailer"
	"github.com/witpeek/infra/rabbitmq"
	redisx "github.com/witpeek/infra/redis"
	termiisender "github.com/witpeek/infra/termii"
	twiliosender "github.com/witpeek/infra/twilio"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/fcm"
	"github.com/witpeek/internal/geo"
	"github.com/witpeek/internal/router"
	"github.com/witpeek/internal/workers"

	jsonlog "github.com/witpeek/helpers/logger"
	"github.com/witpeek/helpers/responses"
)

type Server struct {
	*deps.Dependencies
	ctx                 context.Context
	cancel              context.CancelFunc
	wg                  sync.WaitGroup
	multiWorkerManager  *workers.MultiWorkerManager
	cleanupScheduler    *workers.NotificationCleanupScheduler
	likesCountScheduler *workers.LikesCountScheduler
}

// Newserver creates a new http server and setup routing
func NewServer(config config.Config, store db.Store, logger *jsonlog.Logger) (*Server, error) {
	ctx, cancel := context.WithCancel(context.Background())

	app := fiber.New()
	tokenMaker, err := tokenizer.NewJWTMaker(config.AccessTokenSecret)
	if err != nil {
		cancel()
		return nil, err
	}
	twilioClient := twiliosender.NewClient(config.TwilioAccountSID, config.TwilioAuthToken, config.TwilioPhoneNumber)
	cld, err := cloudinary.SetUpCloudinary(config.CloudinaryCloudName, config.CloudinaryAPIKey, config.CloudinaryAPISecret)
	if err != nil {
		cancel()
		return nil, err
	}
	redisClient, err := redisx.NewRedisClient(config)
	if err != nil {
		cancel()
		logger.PrintError(fmt.Errorf("error connecting to Redis: %w", err), map[string]string{
			"config": "redis",
			"error":  err.Error(),
		})
		return nil, err
	}

	// Initialize FCM service
	fcmService, err := fcm.NewFCMService(config)
	if err != nil {
		cancel()
		logger.PrintError(fmt.Errorf("error initializing FCM service: %w", err), map[string]string{
			"config": "fcm",
			"error":  err.Error(),
		})
		// Don't return error for FCM - let the app run without push notifications
		// but log the warning
		logger.PrintInfo("FCM service disabled - push notifications will not work", map[string]string{
			"warning": "Check FCM configuration in environment variables",
		})
		fcmService = nil
	}

	// Initialize GetStream client
	getStreamClient, err := getstream.NewGetStreamClient(config.GetStreamAPIKey, config.GetStreamAPISecret)
	if err != nil {
		cancel()
		logger.PrintError(fmt.Errorf("error initializing GetStream client: %w", err), map[string]string{
			"config": "getstream",
			"error":  err.Error(),
		})
		return nil, err
	}

	// Initialize Termii client
	termiiClient := termiisender.NewClient(config.TermiiApiKey, config.TermiiBaseUrl)

	// Initialize Mailer
	mailer, err := initMailer(config, logger)
	if err != nil {
		cancel()
		return nil, err
	}

	// Initialize RabbitMQ client
	var rabbitMQClient *rabbitmq.RabbitMQClient
	if config.RabbitMQURL != "" || config.RabbitMQUser != "" {
		rabbitMQClient, err = rabbitmq.NewRabbitMQClient(config)
		if err != nil {
			logger.PrintError(fmt.Errorf("error connecting to RabbitMQ: %w", err), map[string]string{
				"config": "rabbitmq",
				"error":  err.Error(),
			})
			// Don't fail if RabbitMQ is not available - workers will use fallback
			logger.PrintInfo("RabbitMQ not available - workers will use Redis streams as fallback", nil)
			rabbitMQClient = nil
		}
	} else {
		logger.PrintInfo("RabbitMQ not configured - workers will use Redis streams", nil)
	}

	// Offline reverse geocoder used to resolve coordinates to a state code
	// (e.g. US-TX, NG-LA) for the local/national/international feeds.
	// Warm it in the background: loading the boundary dataset takes a few
	// seconds and shouldn't delay server startup.
	geocoder := geo.NewRgeoGeocoder()
	go func() {
		if err := geocoder.Warm(); err != nil {
			logger.PrintError(fmt.Errorf("error loading reverse-geocoding dataset: %w", err), map[string]string{
				"config": "geo",
				"error":  err.Error(),
			})
		} else {
			logger.PrintInfo("Reverse-geocoding dataset loaded", nil)
		}
	}()

	server := &deps.Dependencies{
		Store:           store,
		App:             app,
		Config:          config,
		Logger:          logger,
		Cloudinary:      cld,
		TokenMaker:      tokenMaker,
		Twilio:          twilioClient,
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

	// Initialize multi-worker manager for background processing
	multiWorkerManager := workers.NewDefaultMultiWorkerManager(server)

	// Start all worker managers
	if err := multiWorkerManager.StartAll(ctx); err != nil {
		cancel()
		logger.PrintError(fmt.Errorf("failed to start worker managers: %w", err), nil)
		return nil, err
	}

	// Start notification cleanup scheduler
	cleanupScheduler := workers.NewNotificationCleanupScheduler(server)
	cleanupScheduler.Start()
	logger.PrintInfo("Notification cleanup scheduler started", nil)

	// Start likes count recalculation scheduler (every 20 minutes)
	likesCountScheduler := workers.NewLikesCountScheduler(server)
	likesCountScheduler.Start()
	logger.PrintInfo("Likes count scheduler started", nil)

	router.SetUpRoutes(server)
	responses.InjectLogger(logger)

	return &Server{
		Dependencies:        server,
		ctx:                 ctx,
		cancel:              cancel,
		multiWorkerManager:  multiWorkerManager,
		cleanupScheduler:    cleanupScheduler,
		likesCountScheduler: likesCountScheduler,
	}, nil
}

func Start(addr string, server *Server) error {
	return server.App.Listen(":" + addr)
}

// Shutdown gracefully stops Fiber, Redis, and cleans up
func (s *Server) Shutdown(ctx context.Context) error {
	log.Println("🧹 Cleaning up resources...")

	// Stop all worker managers
	if s.multiWorkerManager != nil {
		log.Println("Stopping all worker managers...")
		if err := s.multiWorkerManager.StopAll(); err != nil {
			s.Logger.PrintError(fmt.Errorf("error stopping worker managers: %w", err), nil)
		} else {
			log.Println("All worker managers stopped")
		}
	}

	// Stop cleanup scheduler
	if s.cleanupScheduler != nil {
		log.Println("Stopping notification cleanup scheduler...")
		s.cleanupScheduler.Stop()
		log.Println("Notification cleanup scheduler stopped")
	}

	// Stop likes count scheduler
	if s.likesCountScheduler != nil {
		log.Println("Stopping likes count scheduler...")
		s.likesCountScheduler.Stop()
		log.Println("Likes count scheduler stopped")
	}

	// Cancel the server context to stop all goroutines
	s.cancel()

	// Wait for all goroutines to finish with a timeout
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		log.Println("✅ All goroutines stopped")
	case <-ctx.Done():
		log.Println("⚠️ Timeout waiting for goroutines to stop")
	}

	// Close Redis client and PubSub connections
	if s.RedisClient != nil && s.RedisClient.Client != nil {
		if err := s.RedisClient.Client.Close(); err != nil {
			s.Logger.PrintError(fmt.Errorf("error closing Redis: %w", err), nil)
		}
	}

	// Close RabbitMQ client
	if s.RabbitMQClient != nil {
		log.Println("Closing RabbitMQ connection...")
		if err := s.RabbitMQClient.Close(); err != nil {
			s.Logger.PrintError(fmt.Errorf("error closing RabbitMQ: %w", err), nil)
		} else {
			log.Println("RabbitMQ connection closed")
		}
	}

	// Shutdown Fiber server with the provided context
	if s.App != nil {
		log.Printf("🔧 Shutting down Fiber server...")
		if err := s.App.ShutdownWithContext(ctx); err != nil {
			s.Logger.PrintError(fmt.Errorf("error shutting down Fiber: %w", err), nil)
			return err
		}
		log.Printf("✅ Fiber server shut down successfully")
	}

	log.Println("✅ Cleanup complete")
	return nil
}

// GetContext returns the server's context for cancellation
func (s *Server) GetContext() context.Context {
	return s.ctx
}

// AddGoroutine tracks a new goroutine
func (s *Server) AddGoroutine() {
	s.wg.Add(1)
}

// GoroutineDone marks a goroutine as completed
func (s *Server) GoroutineDone() {
	s.wg.Done()
}

func initMailer(config config.Config, logger *jsonlog.Logger) (*mailer.Mailer, error) {
	if config.MailgunApiKey == "" || config.MailgunDomain == "" || config.MailgunSender == "" {
		err := errors.New("mailer configuration missing: MailgunApiKey, MailgunDomain, and MailgunSender are required")
		logger.PrintError(err, nil)
		return nil, err
	}

	mailer := mailer.NewMailer(config.MailgunApiKey, config.MailgunDomain, config.MailgunSender)

	return mailer, nil
}
