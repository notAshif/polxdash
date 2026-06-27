package model

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID            uuid.UUID `json:"id" db:"id"`
	WalletAddress string    `json:"wallet_address" db:"wallet_address"`
	Username      string    `json:"username" db:"username"`
	CashBalance   float64   `json:"cash_balance" db:"cash_balance"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
}

type Markets struct {
	ID        string    `json:"id" db:"id"`
	Title     string    `json:"title" db:"title"`
	Category  string    `json:"category" db:"category"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

type Positions struct {
	UserID    uuid.UUID `json:"user_id" db:"user_id"`
	MarketID  string    `json:"market_id" db:"market_id"`
	Outcome   string    `json:"outcome" db:"outcome"`
	Shares    int       `json:"shares" db:"shares"`
	AvgPrice  float64   `json:"avg_price" db:"avg_price"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

type Trades struct {
	ID        uuid.UUID `json:"id" db:"id"`
	UserID    uuid.UUID `json:"user_id" db:"user_id"`
	MarketID  string    `json:"market_id" db:"market_id"`
	TradeType string    `json:"trade_type" db:"trade_type"`
	Outcome   string    `json:"outcome" db:"outcome"`
	Shares    int       `json:"shares" db:"shares"`
	Price     float64   `json:"price" db:"price"`
	TotalCost float64   `json:"total_cost" db:"total_cost"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}
