package market

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type MarketResponse struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Category  string    `json:"category"`
	CreatedAt time.Time `json:"created_at"`
	YesPrice  float64   `json:"yes_price"`
	NoPrice   float64   `json:"no_price"`
	Change24h float64   `json:"change_24h"`
	Volume24h float64   `json:"volume_24h"`
}

type MarketHandler struct {
	db          *pgxpool.Pool
	redisClient *redis.Client
}

func NewMarketHandler(db *pgxpool.Pool, rdb *redis.Client) *MarketHandler {
	return &MarketHandler{
		db:          db,
		redisClient: rdb,
	}
}

// GetMarkets handles GET /api/v1/markets
func (h *MarketHandler) GetMarkets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	category := r.URL.Query().Get("category")

	var rows pgx.Rows
	var err error

	query := "SELECT id, title, category, created_at FROM markets"
	if category != "" {
		query += " WHERE category = $1"
		rows, err = h.db.Query(ctx, query, category)
	} else {
		rows, err = h.db.Query(ctx, query)
	}

	if err != nil {
		http.Error(w, "Failed to query markets from database: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var markets []MarketResponse
	for rows.Next() {
		var m MarketResponse
		if err := rows.Scan(&m.ID, &m.Title, &m.Category, &m.CreatedAt); err != nil {
			http.Error(w, "Failed to scan market row: "+err.Error(), http.StatusInternalServerError)
			return
		}
		markets = append(markets, m)
	}

	if len(markets) == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("[]"))
		return
	}

	// Batch read cached prices from Redis using a pipeline
	pipe := h.redisClient.Pipeline()
	cmds := make([]*redis.MapStringStringCmd, len(markets))
	for i, m := range markets {
		redisKey := "market:" + m.ID + ":prices"
		cmds[i] = pipe.HGetAll(ctx, redisKey)
	}

	// Execute pipeline commands
	_, _ = pipe.Exec(ctx)

	for i := range markets {
		res, err := cmds[i].Result()
		if err == nil && len(res) > 0 {
			markets[i].YesPrice, _ = strconv.ParseFloat(res["yes_price"], 64)
			markets[i].NoPrice, _ = strconv.ParseFloat(res["no_price"], 64)
			markets[i].Change24h, _ = strconv.ParseFloat(res["change_24h"], 64)
			markets[i].Volume24h, _ = strconv.ParseFloat(res["volume_24h"], 64)
		} else {
			// Cache miss: Use default contract values (e.g. 0.50 YES / 0.50 NO)
			markets[i].YesPrice = 0.50
			markets[i].NoPrice = 0.50
			markets[i].Change24h = 0.0
			markets[i].Volume24h = 0.0

			// Save default back to cache asynchronously
			go func(marketID string) {
				bgCtx := context.Background()
				redisKey := "market:" + marketID + ":prices"
				h.redisClient.HSet(bgCtx, redisKey, map[string]any{
					"yes_price":  "0.50",
					"no_price":   "0.50",
					"change_24h": "0.0",
					"volume_24h": "0.0",
				})
			}(markets[i].ID)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(markets)
}

// GetMarketByID handles GET /api/v1/markets/{id}
func (h *MarketHandler) GetMarketByID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	marketID := chi.URLParam(r, "id")

	if marketID == "" {
		http.Error(w, "Market ID parameter is required", http.StatusBadRequest)
		return
	}

	var m MarketResponse
	query := "SELECT id, title, category, created_at FROM markets WHERE id = $1"
	err := h.db.QueryRow(ctx, query, marketID).Scan(&m.ID, &m.Title, &m.Category, &m.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "Market not found", http.StatusNotFound)
			return
		}
		http.Error(w, "Database query error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	redisKey := "market:" + marketID + ":prices"
	res, err := h.redisClient.HGetAll(ctx, redisKey).Result()
	if err == nil && len(res) > 0 {
		m.YesPrice, _ = strconv.ParseFloat(res["yes_price"], 64)
		m.NoPrice, _ = strconv.ParseFloat(res["no_price"], 64)
		m.Change24h, _ = strconv.ParseFloat(res["change_24h"], 64)
		m.Volume24h, _ = strconv.ParseFloat(res["volume_24h"], 64)
	} else {
		// Cache miss: Use default contract values
		m.YesPrice = 0.50
		m.NoPrice = 0.50
		m.Change24h = 0.0
		m.Volume24h = 0.0

		// Save default back to cache asynchronously
		go func(mID string) {
			bgCtx := context.Background()
			h.redisClient.HSet(bgCtx, "market:"+mID+":prices", map[string]any{
				"yes_price":  "0.50",
				"no_price":   "0.50",
				"change_24h": "0.0",
				"volume_24h": "0.0",
			})
		}(marketID)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(m)
}
