package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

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
	defer connPool.Close()

	if err := connPool.Ping(context.Background()); err != nil {
		log.Fatal("could not ping database: ", err)
	}
	log.Println("Connected to the database successfully")

	store := db.NewStore(connPool)
	srv, err := server.NewServer(cfg, store, logger)
	if err != nil {
		logger.PrintFatal(err, nil)
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.Start(cfg.AppPort, srv)
	}()

	// Wait for Ctrl+C / SIGTERM, or for the listener to fail.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	select {
	case <-quit:
	case err := <-serverErr:
		logger.PrintError(err, nil)
	}
	signal.Stop(quit)

	ctx, cancel := context.WithTimeout(context.Background(), server.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.PrintError(err, nil)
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

	return dbConfig
}
