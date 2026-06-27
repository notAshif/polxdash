package auth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mr-tron/base58"
	"github.com/redis/go-redis/v9"
)

type VerifyRequest struct {
	Address   string `json:"address"`
	Signature string `json:"signature"`
	Message   string `json:"message"`
}

type VerifyResponse struct {
	Token    string `json:"token"`
	Username string `json:"username"`
}

type PolymarketVerifyRequest struct {
	Address   string `json:"address"`
	Signature string `json:"signature"`
	Timestamp string `json:"timestamp"`
	Nonce     string `json:"nonce"`
}

type PolymarketVerifyResponse struct {
	Token      string `json:"token"`
	Username   string `json:"username"`
	APIKey     string `json:"apiKey"`
	APISecret  string `json:"apiSecret"`
	Passphrase string `json:"passphrase"`
}

type ConnReq struct {
	WalletAddress string `json:"wallet_address"`
}

type ConnRes struct {
	Nonce string `json:"nonce"`
}

type AuthHandler struct {
	db          *pgxpool.Pool
	redisClient *redis.Client
	jwtSecret   []byte
}

func NewAuthHandler(db *pgxpool.Pool, rdb *redis.Client, secret string) *AuthHandler {
	return &AuthHandler{
		db:          db,
		redisClient: rdb,
		jwtSecret:   []byte(secret),
	}
}

func (h *AuthHandler) PhantomConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
		return
	}

	var req ConnReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body.", http.StatusBadRequest)
		return
	}

	if req.WalletAddress == "" {
		http.Error(w, "wallet address is required.", http.StatusBadRequest)
		return
	}

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		http.Error(w, "Failed to generate nonce.", http.StatusInternalServerError)
		return
	}

	nonce := base64.RawURLEncoding.EncodeToString(b)
	ctx := context.Background()
	key := fmt.Sprintf("phantom:nonce:%s", req.WalletAddress)

	if err := h.redisClient.Set(
		ctx,
		key,
		nonce,
		5*time.Minute,
	).Err(); err != nil {
		http.Error(w, "failed to set redis nonce.", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ConnRes{
		Nonce: nonce,
	})
}

func (h *AuthHandler) VerifyPhantomConnection(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		http.Error(w, "Method not valid.", http.StatusMethodNotAllowed)
		return
	}

	var req VerifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body.", http.StatusBadRequest)
		return
	}

	if req.Address == "" || req.Signature == "" || req.Message == "" {
		http.Error(w, "Missing required parameters: address, signature, or message", http.StatusBadRequest)
		return
	}

	ctx := context.Background()
	rediskey := fmt.Sprintf("phantom:nonce:%s", req.Address)
	storedNonce, err := h.redisClient.Get(ctx, rediskey).Result()
	if err == redis.Nil {
		http.Error(w, "Challenge session is expired or does not exist.", http.StatusUnauthorized)
		return
	} else if err != nil {
		http.Error(w, "Cache check error.", http.StatusInternalServerError)
		return
	}

	expectedMessage := fmt.Sprintf("Verify Polymarket Portal Session: %s", storedNonce)
	if req.Message != expectedMessage {
		http.Error(w, "Signed message content mismatch", http.StatusUnauthorized)
		return
	}

	var isValid bool
	if strings.HasPrefix(strings.ToLower(req.Address), "0x") {
		// EVM signature verification
		sigHex := strings.TrimPrefix(req.Signature, "0x")
		sigBytes, err := hex.DecodeString(sigHex)
		if err != nil || len(sigBytes) != 65 {
			http.Error(w, "Invalid EVM signature format", http.StatusBadRequest)
			return
		}

		if sigBytes[64] >= 27 {
			sigBytes[64] -= 27
		}

		msgBytes := []byte(req.Message)
		prefix := fmt.Sprintf("\x19Ethereum Signed Message:\n%d", len(msgBytes))
		prefixedMsg := append([]byte(prefix), msgBytes...)
		msgHash := crypto.Keccak256(prefixedMsg)

		recoveredPubkey, err := crypto.SigToPub(msgHash, sigBytes)
		if err != nil {
			http.Error(w, "Invalid EVM signature", http.StatusUnauthorized)
			return
		}

		recoveredAddress := crypto.PubkeyToAddress(*recoveredPubkey).Hex()
		isValid = strings.ToLower(recoveredAddress) == strings.ToLower(req.Address)
	} else {
		// Solana verification
		pubKeyBytes, err := base58.Decode(req.Address)
		if err != nil || len(pubKeyBytes) != 32 {
			http.Error(w, "Invalid Solana wallet address format", http.StatusBadRequest)
			return
		}

		sigBytes, err := base58.Decode(req.Signature)
		if err != nil || len(sigBytes) != 64 {
			http.Error(w, "Invalid signature format", http.StatusBadRequest)
			return
		}

		publicKey := ed25519.PublicKey(pubKeyBytes)
		isValid = ed25519.Verify(publicKey, []byte(req.Message), sigBytes)
	}

	if !isValid {
		http.Error(w, "Cryptographic signature verification failed", http.StatusUnauthorized)
		return
	}

	h.redisClient.Del(ctx, rediskey)

	username := fmt.Sprintf("poly_%s_%s", req.Address[:6], req.Address[len(req.Address)-4:])
	var userID string

	query := `
		INSERT INTO users (wallet_address, username)
		VALUES ($1, $2)
		ON CONFLICT (wallet_address) 
		DO UPDATE SET username = COALESCE(users.username, EXCLUDED.username)
		RETURNING id, username;
	`

	err = h.db.QueryRow(ctx, query, req.Address, username).Scan(&userID, &username)
	if err != nil {
		http.Error(w, "Database registration error", http.StatusInternalServerError)
		return
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id":  userID,
		"address":  req.Address,
		"username": username,
		"exp":      time.Now().Add(time.Hour * 24).Unix(),
	})

	tokenString, err := token.SignedString(h.jwtSecret)
	if err != nil {
		http.Error(w, "Token generation error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(VerifyResponse{
		Token:    tokenString,
		Username: username,
	})
}

func (h *AuthHandler) VerifyPolymarketHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req PolymarketVerifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Address == "" || req.Signature == "" || req.Timestamp == "" || req.Nonce == "" {
		http.Error(w, "Missing required parameters: address, signature, timestamp, or nonce", http.StatusBadRequest)
		return
	}

	client := &http.Client{Timeout: 15 * time.Second}
	reqURL := "https://clob.polymarket.com/auth/api-key"

	polyReq, err := http.NewRequest(http.MethodPost, reqURL, nil)
	if err != nil {
		http.Error(w, "Failed to build gateway request", http.StatusInternalServerError)
		return
	}

	polyReq.Header.Set("POLY_ADDRESS", req.Address)
	polyReq.Header.Set("POLY_SIGNATURE", req.Signature)
	polyReq.Header.Set("POLY_TIMESTAMP", req.Timestamp)
	polyReq.Header.Set("POLY_NONCE", req.Nonce)
	polyReq.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(polyReq)
	if err != nil {
		http.Error(w, "Polymarket API gateway unreachable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		var polyErr struct {
			Error string `json:"error"`
		}
		json.NewDecoder(resp.Body).Decode(&polyErr)
		msg := "Polymarket authentication signature failed"
		if polyErr.Error != "" {
			msg = fmt.Sprintf("Polymarket CLOB Error: %s", polyErr.Error)
		}
		http.Error(w, msg, resp.StatusCode)
		return
	}

	var polyCreds struct {
		APIKey     string `json:"api_key"`
		Secret     string `json:"secret"`
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&polyCreds); err != nil {
		http.Error(w, "Failed to parse API credentials response", http.StatusInternalServerError)
		return
	}

	ctx := context.Background()
	username := fmt.Sprintf("poly_%s_%s", req.Address[:6], req.Address[len(req.Address)-4:])
	var userID string

	query := `
		INSERT INTO users (wallet_address, username, polymarket_api_key, polymarket_api_secret, polymarket_api_passphrase)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (wallet_address) 
		DO UPDATE SET 
			polymarket_api_key = EXCLUDED.polymarket_api_key,
			polymarket_api_secret = EXCLUDED.polymarket_api_secret,
			polymarket_api_passphrase = EXCLUDED.polymarket_api_passphrase
		RETURNING id, username;
	`

	err = h.db.QueryRow(ctx, query, req.Address, username, polyCreds.APIKey, polyCreds.Secret, polyCreds.Passphrase).Scan(&userID, &username)
	if err != nil {
		http.Error(w, "Database registration and credentials save error", http.StatusInternalServerError)
		return
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id":  userID,
		"address":  req.Address,
		"username": username,
		"exp":      time.Now().Add(time.Hour * 24).Unix(),
	})

	tokenString, err := token.SignedString(h.jwtSecret)
	if err != nil {
		http.Error(w, "Failed to generate session token", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(PolymarketVerifyResponse{
		Token:      tokenString,
		Username:   username,
		APIKey:     polyCreds.APIKey,
		APISecret:  polyCreds.Secret,
		Passphrase: polyCreds.Passphrase,
	})
}
