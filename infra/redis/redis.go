package redisx

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/witpeek/config"
)

// RedisClient is used for caching only (message queuing uses RabbitMQ)
type RedisClient struct {
	Client *redis.Client
}

func NewRedisClient(cfg config.Config) (*RedisClient, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client := redis.NewClient(&redis.Options{
		Addr:         cfg.RedisAddress,
		Password:     cfg.RedisPassword,
		Username:     cfg.RedisUsername,
		DB:           0,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     10,
	})

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, err
	}

	log.Println("Redis connected (caching only - message queuing uses RabbitMQ)")
	return &RedisClient{Client: client}, nil
}

// Close closes the Redis connection.
func (r *RedisClient) Close() error {
	return r.Client.Close()
}
