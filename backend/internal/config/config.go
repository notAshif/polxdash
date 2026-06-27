package config

import (
	"backend/internal/env"
)

type Config struct {
	Port        string `env:"PORT, default=8080"`                                              // size=8, offset=0
	JwtSecret   string `env:"JWT_SECRET, default=d3cFcBZy8ojLGZ3pwwjOjZr5vrYNbL3F5kTfXAc502U"` // size=16 (0x10), offset=8
	DatabaseUrl string `env:"DATABASE_URL, default=postgresql://user:postgres@localhost:5432/polydb?sslmode=disable"`
	RedisUrl    string `env:"REDIS_URL, default=redis://localhost:6379"`
	RadisApiKey string `env:"RADIS_API_KEY, default=A29lo0he8eb7qrsqaspzel9w0xzkr2rhrz1bcmx7ecpnzvyufvs"`
}

func LoadConfig() *Config {
	return &Config{
		Port: env.GetString("PORT", "8080"),
		JwtSecret: env.GetString("JWT_SECRET", "d3cFcBZy8ojLGZ3pwwjOjZr5vrYNbL3F5kTfXAc502U"),
		DatabaseUrl: env.GetString("DATABASE_URL", "postgresql://user:postgres@localhost:5432/polydb?sslmode=disable"),
		RedisUrl: env.GetString("REDIS_URL", "redis://localhost:6379"),
		RadisApiKey: env.GetString("RADIS_API_KEY", "A29lo0he8eb7qrsqaspzel9w0xzkr2rhrz1bcmx7ecpnzvyufvs"),
	}
}
