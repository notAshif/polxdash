package db

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)


type Postgres struct {
	Pool *pgxpool.Pool
}

func New(databaseUrl string) (*Postgres, error) {
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(databaseUrl)

	if err != nil {
		log.Fatalf("[DB_CONN]:: failed to parse postgres config: %v", err)
	}
	cfg.MaxConns = 25
	cfg.MinConns = 5
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 30 * time.Minute
	cfg.HealthCheckPeriod = time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)

	if err != nil {
		log.Fatalf("[DB_CONN]:: failed to create postgres pool: %v", err)
	}

	return &Postgres{
		Pool: pool,
	}, nil
}

func (p *Postgres) Close(){
	if p.Pool != nil {
		p.Pool.Close()
	}
}
