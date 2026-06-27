package db

import (
	"context"
	"log"

	"github.com/redis/go-redis/v9"
)

type Redis struct {
	Client *redis.Client
}

func NewRedisConn(RedisURL string) (*Redis, error) {
	ctx := context.Background()
	opt, err := redis.ParseURL(RedisURL)
	if err != nil {
		log.Fatalf("[REDIS_CONN]:: failed to parse redis url %v", err)
	}

	client := redis.NewClient(opt)

	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		log.Fatalf("[REDIS_CONN]:: failed to conn redis %v", err)
	}

	return &Redis{
		Client: client,
	}, nil
}

func (r *Redis) Close() {
	r.Client.Close()
}

