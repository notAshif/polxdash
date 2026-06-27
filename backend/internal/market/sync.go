package market

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type GammaMarket struct {
	ID            string `json:"id"`
	Question      string `json:"question"`
	ConditionID   string `json:"conditionId"`
	Outcomes      string `json:"outcomes"`       // E.g. "[\"Yes\", \"No\"]"
	OutcomePrices string `json:"outcomePrices"`  // E.g. "[\"0.52\", \"0.48\"]"
	Volume24hr    any    `json:"volume24hr"`     // Can be float64, string, or nil
}

func SyncMarketsFromPolymarket(db *pgxpool.Pool, rdb *redis.Client) error {
	log.Println("[SYNC]:: Starting Polymarket active markets sync...")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://gamma-api.polymarket.com/markets?active=true&closed=false&limit=15")
	if err != nil {
		return fmt.Errorf("failed fetching from Polymarket API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected API status code: %d", resp.StatusCode)
	}

	var gammaMarkets []GammaMarket
	if err := json.NewDecoder(resp.Body).Decode(&gammaMarkets); err != nil {
		return fmt.Errorf("failed to decode Polymarket API response: %w", err)
	}

	ctx := context.Background()
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	syncedCount := 0
	for _, m := range gammaMarkets {
		if m.ID == "" || m.Question == "" {
			continue
		}

		// 1. Determine category based on title keywords
		category := "General"
		titleLower := strings.ToLower(m.Question)
		if strings.Contains(titleLower, "btc") || strings.Contains(titleLower, "bitcoin") || strings.Contains(titleLower, "solana") || strings.Contains(titleLower, "eth") || strings.Contains(titleLower, "crypto") {
			category = "Crypto"
		} else if strings.Contains(titleLower, "gpt") || strings.Contains(titleLower, "openai") || strings.Contains(titleLower, "apple") || strings.Contains(titleLower, "google") || strings.Contains(titleLower, "ai") || strings.Contains(titleLower, "tech") {
			category = "Tech"
		} else if strings.Contains(titleLower, "trump") || strings.Contains(titleLower, "biden") || strings.Contains(titleLower, "election") || strings.Contains(titleLower, "harris") || strings.Contains(titleLower, "us") || strings.Contains(titleLower, "president") {
			category = "Politics"
		} else if strings.Contains(titleLower, "album") || strings.Contains(titleLower, "movie") || strings.Contains(titleLower, "carti") || strings.Contains(titleLower, "drake") || strings.Contains(titleLower, "show") || strings.Contains(titleLower, "music") {
			category = "Pop Culture"
		} else if strings.Contains(titleLower, "spacex") || strings.Contains(titleLower, "mars") || strings.Contains(titleLower, "nasa") || strings.Contains(titleLower, "science") {
			category = "Science"
		}

		// 2. Insert into PostgreSQL markets table
		_, err = tx.Exec(ctx, `
			INSERT INTO markets (id, title, category, condition_id) 
			VALUES ($1, $2, $3, $4) 
			ON CONFLICT (id) 
			DO UPDATE SET title = EXCLUDED.title, category = EXCLUDED.category, condition_id = EXCLUDED.condition_id
		`, m.ID, m.Question, category, m.ConditionID)
		if err != nil {
			log.Printf("[SYNC_ERR]:: Failed to insert market %s: %v\n", m.ID, err)
			continue
		}

		// 3. Parse initial prices from outcomePrices string
		yesPrice := 0.50
		noPrice := 0.50
		if m.OutcomePrices != "" {
			var prices []string
			if err := json.Unmarshal([]byte(m.OutcomePrices), &prices); err == nil && len(prices) >= 2 {
				if y, err := strconv.ParseFloat(prices[0], 64); err == nil {
					yesPrice = y
				}
				if n, err := strconv.ParseFloat(prices[1], 64); err == nil {
					noPrice = n
				}
			}
		}

		// 4. Parse 24h volume
		volume24h := 0.0
		switch v := m.Volume24hr.(type) {
		case float64:
			volume24h = v
		case string:
			volume24h, _ = strconv.ParseFloat(v, 64)
		}

		// 5. Cache inside Redis
		redisKey := "market:" + m.ID + ":prices"
		err = rdb.HSet(ctx, redisKey, map[string]any{
			"yes_price":  strconv.FormatFloat(yesPrice, 'f', 2, 64),
			"no_price":   strconv.FormatFloat(noPrice, 'f', 2, 64),
			"change_24h": "0.0",
			"volume_24h": strconv.FormatFloat(volume24h, 'f', 0, 64),
		}).Err()
		if err != nil {
			log.Printf("[SYNC_ERR]:: Failed to cache prices in Redis for market %s: %v\n", m.ID, err)
		}

		syncedCount++
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	log.Printf("[SYNC_SUCCESS]:: Synced %d active markets from Polymarket.\n", syncedCount)
	return nil
}
