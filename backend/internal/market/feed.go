package market

import (
	"context"
	"encoding/json"
	"log"
	"math/rand"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type MarketUpdate struct {
	MarketID  string  `json:"market_id"`
	YesPrice  float64 `json:"yes_price"`
	NoPrice   float64 `json:"no_price"`
	Change24h float64 `json:"change_24h"`
	Volume24h float64 `json:"volume_24h"`
}

type OracleFeed struct {
	db          *pgxpool.Pool
	redisClient *redis.Client
}

func NewOracleFeed(db *pgxpool.Pool, rdb *redis.Client) *OracleFeed {
	return &OracleFeed{
		db:          db,
		redisClient: rdb,
	}
}

// Start runs the pricing engine in a background loop
func (f *OracleFeed) Start(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	log.Println("[ORACLE]:: Background pricing engine started.")

	for {
		select {
		case <-ctx.Done():
			log.Println("[ORACLE]:: Stopping pricing engine.")
			return
		case <-ticker.C:
			f.tickMarkets(ctx)
		}
	}
}

func (f *OracleFeed) tickMarkets(ctx context.Context) {
	// 1. Fetch active market IDs from PostgreSQL
	rows, err := f.db.Query(ctx, "SELECT id FROM markets")
	if err != nil {
		log.Printf("[ORACLE_ERR]:: Failed to fetch markets: %v\n", err)
		return
	}
	defer rows.Close()

	var marketIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			marketIDs = append(marketIDs, id)
		}
	}

	// 2. Loop through markets and swing prices
	for _, id := range marketIDs {
		// Read previous cached rates or default to 0.50
		redisKey := "market:" + id + ":prices"
		prev, _ := f.redisClient.HGetAll(ctx, redisKey).Result()

		yesPrice := 0.50
		noPrice := 0.50
		volume := 10000.0

		if len(prev) > 0 {
			if y, err := strconv.ParseFloat(prev["yes_price"], 64); err == nil {
				yesPrice = y
			}
			if v, err := strconv.ParseFloat(prev["volume_24h"], 64); err == nil {
				volume = v
			}
		}

		// Swing price randomly by up to +/- 0.03
		change := (rand.Float64() * 0.06) - 0.03
		yesPrice = yesPrice + change

		// Keep price boundaries between 0.01 and 0.99
		if yesPrice < 0.01 {
			yesPrice = 0.01
		} else if yesPrice > 0.99 {
			yesPrice = 0.99
		}
		noPrice = 1.0 - yesPrice // binary market sum contract rate is 1.0

		// Increase volume slightly
		volume += float64(rand.Intn(500) + 100)

		// 3. Write new prices to Redis Hash
		err = f.redisClient.HSet(ctx, redisKey, map[string]any{
			"yes_price":  strconv.FormatFloat(yesPrice, 'f', 2, 64),
			"no_price":   strconv.FormatFloat(noPrice, 'f', 2, 64),
			"change_24h": strconv.FormatFloat(change*100.0, 'f', 1, 64),
			"volume_24h": strconv.FormatFloat(volume, 'f', 0, 64),
		}).Err()
		if err != nil {
			log.Printf("[ORACLE_ERR]:: Failed caching price for market %s: %v\n", id, err)
			continue
		}

		// 4. Publish update payload to Pub/Sub
		updatePayload := MarketUpdate{
			MarketID:  id,
			YesPrice:  parseFloat(yesPrice),
			NoPrice:   parseFloat(noPrice),
			Change24h: parseFloat(change * 100),
			Volume24h: volume,
		}

		payloadBytes, _ := json.Marshal(updatePayload)
		if err := f.redisClient.Publish(ctx, "market_updates", payloadBytes).Err(); err != nil {
			log.Printf("[ORACLE_ERR]:: Failed to publish update for market %s: %v\n", id, err)
		}
	}
}

func parseFloat(val float64) float64 {
	formatted, _ := strconv.ParseFloat(strconv.FormatFloat(val, 'f', 2, 64), 64)
	return formatted
}
