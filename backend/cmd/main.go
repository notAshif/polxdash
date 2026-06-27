package main

import (
	"backend/internal/auth"
	"backend/internal/config"
	"backend/internal/db"
	internalMarket "backend/internal/market"
	"backend/internal/socket"
	"backend/market"
	"backend/trade"
	"context"
	"fmt"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("[WARN]:: .env file not found, falling back to system environment variables")
	}

	cfg := config.LoadConfig()

	postgres, err := db.New(cfg.DatabaseUrl)
	if err != nil {
		log.Fatalf("[MAIN_DB_CONN]:: failed to connect to database: %v", err)
	}
	defer postgres.Close()

	redisDB, err := db.NewRedisConn(cfg.RedisUrl)
	if err != nil {
		log.Fatalf("[REDIS_CONN]:: failed to connect to redis: %v", err)
	}
	defer redisDB.Close()

	fmt.Println("[SUCCESS]:: Connected to PostgreSQL and Redis successfully")

	// Sync active markets from Polymarket API
	if err := internalMarket.SyncMarketsFromPolymarket(postgres.Pool, redisDB.Client); err != nil {
		log.Printf("[SYNC_WARN]:: Failed to sync markets from Polymarket on start: %v\n", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	wsHub := socket.NewHub(redisDB.Client, cfg.JwtSecret)
	go wsHub.Run(ctx)

	oracleFeed := internalMarket.NewOracleFeed(postgres.Pool, redisDB.Client)
	go oracleFeed.Start(ctx)

	r := chi.NewRouter()

	// Core middleware
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)

	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			if req.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, req)
		})
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok","service":"polxdosh-backend"}`))
	})

	authHandler := auth.NewAuthHandler(postgres.Pool, redisDB.Client, cfg.JwtSecret)
	marketHandler := market.NewMarketHandler(postgres.Pool, redisDB.Client)
	tradeHandler := trade.NewTradeHandler(postgres.Pool, redisDB.Client)

	r.Route("/api/v1/auth", func(r chi.Router) {
		// POST /api/v1/auth/phantom/connect  – generate nonce challenge
		r.Post("/phantom/connect", authHandler.PhantomConnect)

		// POST /api/v1/auth/phantom/verify   – verify signature, issue JWT
		r.Post("/phantom/verify", authHandler.VerifyPhantomConnection)

		// POST /api/v1/auth/polymarket/verify – Polymarket CLOB credential exchange
		r.Post("/polymarket/verify", authHandler.VerifyPolymarketHandler)
	})

	r.Route("/api/v1/markets", func(r chi.Router) {
		r.Get("/", marketHandler.GetMarkets)
		r.Get("/{id}", marketHandler.GetMarketByID)
	})

	r.Route("/api/v1/portfolio", func(r chi.Router) {
		r.Use(authHandler.JWTMiddleware)
		r.Get("/", tradeHandler.GetPortfolio)
	})

	r.Route("/api/v1/trades", func(r chi.Router) {
		r.Use(authHandler.JWTMiddleware)
		r.Post("/", tradeHandler.ExecuteTrade)
		r.Post("/liquidate", tradeHandler.LiquidatePosition)
	})

	r.Get("/ws", wsHub.HandleWebSocket)

	addr := ":" + cfg.Port
	fmt.Printf("[SERVER]:: Listening on http://localhost%s\n", addr)

	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("[SERVER]:: Failed to start server: %v", err)
	}
}
