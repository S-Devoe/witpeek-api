package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/witpeek/config"
	_ "github.com/witpeek/docs"
	jsonlog "github.com/witpeek/helpers/logger"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/server"
)

// @title        Witpeek API
// @version      1.0
// @description  Welcome to Witpeek API, Happy Coding 😎
// @BasePath     /api/v1
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Type "Bearer" followed by a space and your token.
func main() {
	cfg := config.LoadConfig()
	logger := jsonlog.New(os.Stdout, jsonlog.LevelInfo)

	connPool, err := pgxpool.NewWithConfig(context.Background(), PgxConfig(&cfg))
	if err != nil {
		log.Fatal("error while connecting to the database ", err)
	}

	// Test database connectivity is successful
	connection, err := connPool.Acquire(context.Background())
	if err != nil {
		log.Fatal("error while acquiring connection to the database ", err)
	}

	err = connection.Ping(context.Background())
	if err != nil {
		log.Fatal("Could not ping database")
	}
	connection.Release() // Release the test connection back to the pool

	defer func() {
		go func() {
			connPool.Close()
		}()
		// Give database cleanup a reasonable timeout
		time.Sleep(100 * time.Millisecond)
	}()

	log.Println("Connected to the database successfully")

	store := db.NewStore(connPool)
	srv, err := server.NewServer(cfg, store, logger)
	if err != nil {
		logger.PrintFatal(err, nil)
	}

	// Start server in a goroutine
	serverDone := make(chan error, 1)
	go func() {
		if err := server.Start(cfg.AppPort, srv); err != nil {
			logger.PrintError(err, nil)
			serverDone <- err
		} else {
			serverDone <- nil
		}
	}()

	// Wait for interrupt signal (Ctrl+C / SIGTERM)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	signal.Stop(quit)
	signal.Reset(os.Interrupt, syscall.SIGTERM)
	close(quit)

	// Graceful shutdown context
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Shutdown server and connections
	if err := srv.Shutdown(ctx); err != nil {
		logger.PrintError(err, nil)
	}

	// Wait for the server goroutine to complete
	select {
	case <-serverDone:
		log.Println("✅ Server goroutine completed")
	case <-time.After(2 * time.Second):
		log.Println("⚠️ Timeout waiting for server goroutine to complete")
	}

	log.Println("✅ Server stopped cleanly")
}

// PgxConfig creates and configures a PostgreSQL connection pool
func PgxConfig(cfg *config.Config) *pgxpool.Config {
	const defaultMaxConns = int32(200)
	const defaultMinConns = int32(1)
	const defaultMaxConnLifetime = time.Hour
	const defaultMaxConnIdletime = time.Minute * 30
	const defaultHealthCheckPeriod = time.Minute
	const defaultConnecTimeout = time.Second * 20

	dbConfig, err := pgxpool.ParseConfig(cfg.DBSource)
	if err != nil {
		log.Fatal("failed to create a config, error:", err)
	}
	dbConfig.MaxConns = defaultMaxConns
	dbConfig.MinConns = defaultMinConns
	dbConfig.MaxConnLifetime = defaultMaxConnLifetime
	dbConfig.MaxConnIdleTime = defaultMaxConnIdletime
	dbConfig.HealthCheckPeriod = defaultHealthCheckPeriod
	dbConfig.ConnConfig.ConnectTimeout = defaultConnecTimeout

	dbConfig.BeforeAcquire = func(ctx context.Context, c *pgx.Conn) bool {
		return true
	}

	dbConfig.AfterRelease = func(c *pgx.Conn) bool {
		return true
	}

	return dbConfig
}
