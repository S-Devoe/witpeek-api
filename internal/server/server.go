package server

import (
	"context"
	"fmt"
	"log"
	"sync"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/config"
	"github.com/witpeek/infra/cloudinary"
	redisx "github.com/witpeek/infra/redis"
	twiliosender "github.com/witpeek/infra/twilio"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/router"
	"github.com/witpeek/internal/workers"

	jsonlog "github.com/witpeek/helpers/logger"
	"github.com/witpeek/helpers/responses"
)

type Server struct {
	*deps.Dependencies
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup
	workerManager *workers.WorkerManager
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

	server := &deps.Dependencies{
		Store:       store,
		App:         app,
		Config:      config,
		Logger:      logger,
		Cloudinary:  cld,
		TokenMaker:  tokenMaker,
		Twilio:      twilioClient,
		RedisClient: redisClient,
		Ctx:         ctx,
		Cancel:      cancel,
	}

	// Initialize worker manager for posts background processing
	workerManager := workers.NewWorkerManager(server, workers.DefaultConfig())

	// Start worker manager
	if err := workerManager.Start(ctx); err != nil {
		cancel()
		logger.PrintError(fmt.Errorf("failed to start worker manager: %w", err), nil)
		return nil, err
	}

	router.SetUpRoutes(server)
	responses.InjectLogger(logger)

	return &Server{
		Dependencies:  server,
		ctx:           ctx,
		cancel:        cancel,
		workerManager: workerManager,
	}, nil
}

func Start(addr string, server *Server) error {
	return server.App.Listen(":" + addr)
}

// Shutdown gracefully stops Fiber, Redis, and cleans up
func (s *Server) Shutdown(ctx context.Context) error {
	log.Println("🧹 Cleaning up resources...")

	// Stop worker manager first
	if s.workerManager != nil {
		log.Println("🔧 Stopping worker manager...")
		if err := s.workerManager.Stop(); err != nil {
			s.Logger.PrintError(fmt.Errorf("error stopping worker manager: %w", err), nil)
		} else {
			log.Println("✅ Worker manager stopped")
		}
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
