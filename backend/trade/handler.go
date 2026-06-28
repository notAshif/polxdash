package trade

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"backend/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type PositionItem struct {
	MarketID    string  `json:"market_id"`
	MarketTitle string  `json:"market_title"`
	Outcome     string  `json:"outcome"`
	Shares      int     `json:"shares"`
	AvgPrice    float64 `json:"avg_price"`
}

type PortfolioResponse struct {
	UserID        string         `json:"user_id"`
	WalletAddress string         `json:"wallet_address"`
	Username      string         `json:"username"`
	CashBalance   float64        `json:"cash_balance"`
	PositionCount int            `json:"position_count"`
	Positions     []PositionItem `json:"positions"`
}

type ExecuteTradeRequest struct {
	MarketID string `json:"market_id"`
	Type     string `json:"type"`    // "BUY" or "SELL"
	Outcome  string `json:"outcome"` // "YES" or "NO"
	Shares   int    `json:"shares"`
}

type ExecuteTradeResponse struct {
	Status    string  `json:"status"`
	TradeType string  `json:"trade_type"`
	MarketID  string  `json:"market_id"`
	Outcome   string  `json:"outcome"`
	Shares    int     `json:"shares"`
	Price     float64 `json:"price"`
	TotalCost float64 `json:"total_cost"`
}

type LiquidateRequest struct {
	MarketID string `json:"market_id"`
	Outcome  string `json:"outcome"` // "YES" or "NO"
}

type LiquidateResponse struct {
	Status           string  `json:"status"`
	MarketID         string  `json:"market_id"`
	Outcome          string  `json:"outcome"`
	SharesLiquidated int     `json:"shares_liquidated"`
	Price            float64 `json:"price"`
	TotalProceeds    float64 `json:"total_proceeds"`
}

type TradeHandler struct {
	db          *pgxpool.Pool
	redisClient *redis.Client
}

func NewTradeHandler(db *pgxpool.Pool, rdb *redis.Client) *TradeHandler {
	return &TradeHandler{
		db:          db,
		redisClient: rdb,
	}
}

type PolymarketPosition struct {
	ConditionID  string `json:"conditionId"`
	Asset        string `json:"asset"`
	Size         any    `json:"size"`
	AvgPrice     any    `json:"avgPrice"`
	Outcome      string `json:"outcome"`
	TokenOutcome string `json:"token_outcome"`
}

func fetchERC20Balance(rpcURL string, tokenAddress string, userAddress string) (float64, error) {
	cleanAddr := strings.ToLower(strings.TrimPrefix(userAddress, "0x"))
	paddedAddr := fmt.Sprintf("%064s", cleanAddr)
	data := "0x70a08231" + paddedAddr

	payload := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "eth_call",
		"params": []interface{}{
			map[string]string{
				"to":   tokenAddress,
				"data": data,
			},
			"latest",
		},
		"id": 1,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequest("POST", rpcURL, bytes.NewBuffer(bodyBytes))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	var res struct {
		Result string `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return 0, err
	}

	if res.Result == "" || res.Result == "0x" {
		return 0, nil
	}

	hexVal := strings.TrimPrefix(res.Result, "0x")
	val, err := strconv.ParseUint(hexVal, 16, 64)
	if err != nil {
		return 0, err
	}

	return float64(val) / 1000000.0, nil
}

func fetchTotalUSDCBalance(userAddress string) float64 {
	rpcURL := "https://polygon-rpc.com/"
	balance1, err1 := fetchERC20Balance(rpcURL, "0x3c499c542cEF5E3811e1192ce70d8cC03d5c3359", userAddress) // Native
	balance2, err2 := fetchERC20Balance(rpcURL, "0x2791bca1f2de4661ed88a30c99a7a9449aa84174", userAddress) // Bridged
	if err1 != nil && err2 != nil {
		log.Printf("[EVM_BAL_ERR]:: Failed to fetch USDC balances: %v, %v\n", err1, err2)
		return 0
	}
	return balance1 + balance2
}

func parseValToFloat(val any) float64 {
	switch v := val.(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	default:
		return 0
	}
}

// GetPortfolio handles GET /api/v1/portfolio
func (h *TradeHandler) GetPortfolio(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Extract authenticated user claims
	claims, ok := ctx.Value(auth.ContextUserKey).(*auth.ClaimHandler)
	if !ok || claims == nil {
		http.Error(w, "Unauthorized session details not found", http.StatusUnauthorized)
		return
	}

	// 1. Check if the user is an EVM wallet
	if strings.HasPrefix(strings.ToLower(claims.WalletAddress), "0x") {
		log.Printf("[PORTFOLIO]:: Fetching real-time Polymarket portfolio for EVM address: %s\n", claims.WalletAddress)
		
		// Query live USDC balance
		cashBalance := fetchTotalUSDCBalance(claims.WalletAddress)

		// Fetch positions from Polymarket Data API
		client := &http.Client{Timeout: 10 * time.Second}
		polyURL := fmt.Sprintf("https://data-api.polymarket.com/positions?user=%s", claims.WalletAddress)
		resp, err := client.Get(polyURL)
		
		var positions []PositionItem
		if err == nil && resp.StatusCode == http.StatusOK {
			var polyPositions []PolymarketPosition
			if err := json.NewDecoder(resp.Body).Decode(&polyPositions); err == nil {
				for _, p := range polyPositions {
					size := int(parseValToFloat(p.Size))
					if size <= 0 {
						continue
					}

					avgPrice := parseValToFloat(p.AvgPrice)
					outcome := p.Outcome
					if outcome == "" {
						outcome = p.TokenOutcome
					}
					outcome = strings.ToUpper(outcome)
					if outcome != "YES" && outcome != "NO" {
						outcome = "YES" // Default fallback
					}

					// Find the market in database matching condition_id
					var marketID, marketTitle string
					err := h.db.QueryRow(ctx, "SELECT id, title FROM markets WHERE condition_id = $1", p.ConditionID).Scan(&marketID, &marketTitle)
					if err != nil {
						// Market not synced locally yet, use custom label placeholder
						marketID = p.ConditionID
						marketTitle = fmt.Sprintf("Polymarket Conditional Asset (%s)", p.ConditionID[:8])
					}

					positions = append(positions, PositionItem{
						MarketID:    marketID,
						MarketTitle: marketTitle,
						Outcome:     outcome,
						Shares:      size,
						AvgPrice:    avgPrice,
					})
				}
			}
			resp.Body.Close()
		} else {
			if resp != nil {
				resp.Body.Close()
			}
			log.Printf("[PORTFOLIO_WARN]:: Failed fetching Polymarket positions: %v\n", err)
		}

		if positions == nil {
			positions = []PositionItem{}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(PortfolioResponse{
			UserID:        claims.UserID,
			WalletAddress: claims.WalletAddress,
			Username:      claims.Username,
			CashBalance:   cashBalance,
			PositionCount: len(positions),
			Positions:     positions,
		})
		return
	}

	// 2. Fallback to mock local database for Solana / mock sessions
	var cashBalance float64
	err := h.db.QueryRow(ctx, "SELECT cash_balance FROM users WHERE id = $1", claims.UserID).Scan(&cashBalance)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "User record not found in database", http.StatusNotFound)
			return
		}
		http.Error(w, "Database error reading user: "+err.Error(), http.StatusInternalServerError)
		return
	}

	rows, err := h.db.Query(ctx, `
		SELECT p.market_id, m.title, p.outcome, p.shares, p.avg_price
		FROM positions p
		JOIN markets m ON p.market_id = m.id
		WHERE p.user_id = $1
	`, claims.UserID)
	if err != nil {
		http.Error(w, "Database error reading positions: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var positions []PositionItem
	for rows.Next() {
		var p PositionItem
		if err := rows.Scan(&p.MarketID, &p.MarketTitle, &p.Outcome, &p.Shares, &p.AvgPrice); err != nil {
			http.Error(w, "Database row scanning error: "+err.Error(), http.StatusInternalServerError)
			return
		}
		positions = append(positions, p)
	}

	if positions == nil {
		positions = []PositionItem{}
	}

	response := PortfolioResponse{
		UserID:        claims.UserID,
		WalletAddress: claims.WalletAddress,
		Username:      claims.Username,
		CashBalance:   cashBalance,
		PositionCount: len(positions),
		Positions:     positions,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// ExecuteTrade handles POST /api/v1/trades
func (h *TradeHandler) ExecuteTrade(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Extract authenticated user claims
	claims, ok := ctx.Value(auth.ContextUserKey).(*auth.ClaimHandler)
	if !ok || claims == nil {
		http.Error(w, "Unauthorized session details not found", http.StatusUnauthorized)
		return
	}

	var req ExecuteTradeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}

	// Input Validation
	if req.MarketID == "" {
		http.Error(w, "market_id is required", http.StatusBadRequest)
		return
	}
	if req.Type != "BUY" && req.Type != "SELL" {
		http.Error(w, "type must be BUY or SELL", http.StatusBadRequest)
		return
	}
	if req.Outcome != "YES" && req.Outcome != "NO" {
		http.Error(w, "outcome must be YES or NO", http.StatusBadRequest)
		return
	}
	if req.Shares <= 0 {
		http.Error(w, "shares must be greater than 0", http.StatusBadRequest)
		return
	}

	// Verify market exists
	var marketExists bool
	err := h.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM markets WHERE id = $1)", req.MarketID).Scan(&marketExists)
	if err != nil {
		http.Error(w, "Database verification error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if !marketExists {
		http.Error(w, "Market does not exist", http.StatusBadRequest)
		return
	}

	// Fetch current price from Redis
	price := 0.50 // default fallback
	redisKey := "market:" + req.MarketID + ":prices"
	redisPrices, err := h.redisClient.HGetAll(ctx, redisKey).Result()
	if err == nil && len(redisPrices) > 0 {
		priceField := "yes_price"
		if req.Outcome == "NO" {
			priceField = "no_price"
		}
		if pVal, exists := redisPrices[priceField]; exists {
			if parsedPrice, parseErr := strconv.ParseFloat(pVal, 64); parseErr == nil {
				price = parsedPrice
			}
		}
	}

	totalCost := float64(req.Shares) * price

	// Start Database Transaction
	tx, err := h.db.Begin(ctx)
	if err != nil {
		http.Error(w, "Failed to start database transaction: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(ctx)

	if req.Type == "BUY" {
		// Verify and lock user balance
		var cashBalance float64
		err = tx.QueryRow(ctx, "SELECT cash_balance FROM users WHERE id = $1 FOR UPDATE", claims.UserID).Scan(&cashBalance)
		if err != nil {
			http.Error(w, "Failed to retrieve user balance: "+err.Error(), http.StatusInternalServerError)
			return
		}

		if cashBalance < totalCost {
			http.Error(w, "Insufficient cash balance to complete trade", http.StatusBadRequest)
			return
		}

		// Deduct user balance
		cmd, err := tx.Exec(ctx, "UPDATE users SET cash_balance = cash_balance - $1 WHERE id = $2 AND cash_balance >= $1", totalCost, claims.UserID)
		if err != nil {
			http.Error(w, "Failed to deduct balance: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if cmd.RowsAffected() == 0 {
			http.Error(w, "Insufficient balance or updates aborted", http.StatusBadRequest)
			return
		}

		// Upsert position holding
		_, err = tx.Exec(ctx, `
			INSERT INTO positions (user_id, market_id, outcome, shares, avg_price)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (user_id, market_id, outcome) 
			DO UPDATE SET 
				avg_price = ((positions.shares * positions.avg_price) + ($4 * $5)) / (positions.shares + $4),
				shares = positions.shares + $4,
				updated_at = CURRENT_TIMESTAMP;
		`, claims.UserID, req.MarketID, req.Outcome, req.Shares, price)
		if err != nil {
			http.Error(w, "Failed to upsert positions register: "+err.Error(), http.StatusInternalServerError)
			return
		}

		// Write transaction audit log
		_, err = tx.Exec(ctx, `
			INSERT INTO trades (user_id, market_id, trade_type, outcome, shares, price, total_cost)
			VALUES ($1, $2, 'BUY', $3, $4, $5, $6);
		`, claims.UserID, req.MarketID, req.Outcome, req.Shares, price, totalCost)
		if err != nil {
			http.Error(w, "Failed to write trade log: "+err.Error(), http.StatusInternalServerError)
			return
		}

	} else {
		// SELL Trade
		// Verify and lock user shares in positions
		var currentShares int
		var avgPrice float64
		err = tx.QueryRow(ctx, `
			SELECT shares, avg_price FROM positions 
			WHERE user_id = $1 AND market_id = $2 AND outcome = $3 FOR UPDATE
		`, claims.UserID, req.MarketID, req.Outcome).Scan(&currentShares, &avgPrice)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				http.Error(w, "No active position found to sell", http.StatusBadRequest)
				return
			}
			http.Error(w, "Failed to check position holding: "+err.Error(), http.StatusInternalServerError)
			return
		}

		if currentShares < req.Shares {
			http.Error(w, "Insufficient shares to execute sell order", http.StatusBadRequest)
			return
		}

		// Decrement/Delete position
		if currentShares == req.Shares {
			_, err = tx.Exec(ctx, `
				DELETE FROM positions 
				WHERE user_id = $1 AND market_id = $2 AND outcome = $3;
			`, claims.UserID, req.MarketID, req.Outcome)
		} else {
			_, err = tx.Exec(ctx, `
				UPDATE positions SET shares = shares - $1, updated_at = CURRENT_TIMESTAMP
				WHERE user_id = $2 AND market_id = $3 AND outcome = $4;
			`, req.Shares, claims.UserID, req.MarketID, req.Outcome)
		}
		if err != nil {
			http.Error(w, "Failed to update positions holding: "+err.Error(), http.StatusInternalServerError)
			return
		}

		// Add proceeds to cash balance
		_, err = tx.Exec(ctx, "UPDATE users SET cash_balance = cash_balance + $1 WHERE id = $2", totalCost, claims.UserID)
		if err != nil {
			http.Error(w, "Failed to credit user balance: "+err.Error(), http.StatusInternalServerError)
			return
		}

		// Write transaction audit log
		_, err = tx.Exec(ctx, `
			INSERT INTO trades (user_id, market_id, trade_type, outcome, shares, price, total_cost)
			VALUES ($1, $2, 'SELL', $3, $4, $5, $6);
		`, claims.UserID, req.MarketID, req.Outcome, req.Shares, price, totalCost)
		if err != nil {
			http.Error(w, "Failed to write trade log: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	// Commit Transaction
	if err := tx.Commit(ctx); err != nil {
		http.Error(w, "Failed to commit database transaction: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(ExecuteTradeResponse{
		Status:    "success",
		TradeType: req.Type,
		MarketID:  req.MarketID,
		Outcome:   req.Outcome,
		Shares:    req.Shares,
		Price:     price,
		TotalCost: totalCost,
	})
}

// LiquidatePosition handles POST /api/v1/trades/liquidate
func (h *TradeHandler) LiquidatePosition(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Extract authenticated user claims
	claims, ok := ctx.Value(auth.ContextUserKey).(*auth.ClaimHandler)
	if !ok || claims == nil {
		http.Error(w, "Unauthorized session details not found", http.StatusUnauthorized)
		return
	}

	var req LiquidateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}

	// Input Validation
	if req.MarketID == "" {
		http.Error(w, "market_id is required", http.StatusBadRequest)
		return
	}
	if req.Outcome != "YES" && req.Outcome != "NO" {
		http.Error(w, "outcome must be YES or NO", http.StatusBadRequest)
		return
	}

	// Fetch current price from Redis
	price := 0.50 // default fallback
	redisKey := "market:" + req.MarketID + ":prices"
	redisPrices, err := h.redisClient.HGetAll(ctx, redisKey).Result()
	if err == nil && len(redisPrices) > 0 {
		priceField := "yes_price"
		if req.Outcome == "NO" {
			priceField = "no_price"
		}
		if pVal, exists := redisPrices[priceField]; exists {
			if parsedPrice, parseErr := strconv.ParseFloat(pVal, 64); parseErr == nil {
				price = parsedPrice
			}
		}
	}

	// Start Database Transaction
	tx, err := h.db.Begin(ctx)
	if err != nil {
		http.Error(w, "Failed to start database transaction: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(ctx)

	// Verify and lock position
	var currentShares int
	var avgPrice float64
	err = tx.QueryRow(ctx, `
		SELECT shares, avg_price FROM positions 
		WHERE user_id = $1 AND market_id = $2 AND outcome = $3 FOR UPDATE
	`, claims.UserID, req.MarketID, req.Outcome).Scan(&currentShares, &avgPrice)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "No active position found to liquidate", http.StatusBadRequest)
			return
		}
		http.Error(w, "Failed to lock position holding: "+err.Error(), http.StatusInternalServerError)
		return
	}

	totalProceeds := float64(currentShares) * price

	// Delete position row
	_, err = tx.Exec(ctx, `
		DELETE FROM positions 
		WHERE user_id = $1 AND market_id = $2 AND outcome = $3;
	`, claims.UserID, req.MarketID, req.Outcome)
	if err != nil {
		http.Error(w, "Failed to liquidate position registry: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Credit cash balance
	_, err = tx.Exec(ctx, "UPDATE users SET cash_balance = cash_balance + $1 WHERE id = $2", totalProceeds, claims.UserID)
	if err != nil {
		http.Error(w, "Failed to credit user balance: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Write trade audit log
	_, err = tx.Exec(ctx, `
		INSERT INTO trades (user_id, market_id, trade_type, outcome, shares, price, total_cost)
		VALUES ($1, $2, 'SELL', $3, $4, $5, $6);
	`, claims.UserID, req.MarketID, req.Outcome, currentShares, price, totalProceeds)
	if err != nil {
		http.Error(w, "Failed to write liquidation trade log: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Commit Transaction
	if err := tx.Commit(ctx); err != nil {
		http.Error(w, "Failed to commit database transaction: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(LiquidateResponse{
		Status:           "success",
		MarketID:         req.MarketID,
		Outcome:          req.Outcome,
		SharesLiquidated: currentShares,
		Price:            price,
		TotalProceeds:    totalProceeds,
	})
}
