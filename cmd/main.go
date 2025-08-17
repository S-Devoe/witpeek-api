package main

import (
	"context"
	"log"
	"os"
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
	connection, err := connPool.Acquire(context.Background())
	if err != nil {
		log.Fatal("error while aquiring connection to the database ", err)

	}
	err = connection.Ping(context.Background())
	if err != nil {
		log.Fatal("Could not ping database")
	}

	defer connPool.Close()
	log.Println("Connected to the database successfully")

	store := db.NewStore(connPool)
	runApiServer(cfg, store, logger)
}

func runApiServer(config config.Config, store db.Store, logger *jsonlog.Logger) {
	serv, err := server.NewServer(config, store, logger)
	if err != nil {
		log.Fatal("cannot create server: ", err)
	}

	err = server.Start(config.AppPort, serv)
	if err != nil {
		log.Fatal("cannot start server: ", err)
	}
}

func PgxConfig(cfg *config.Config) *pgxpool.Config {
	const defaultMaxConns = int32(10)
	const defaultMinConns = int32(0)
	const defaultMaxConnLifetime = time.Hour
	const defaultMaxConnIdletime = time.Minute * 30
	const defaultHealthCheckPeriod = time.Minute
	const defaultConnecTimeout = time.Second * 50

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
