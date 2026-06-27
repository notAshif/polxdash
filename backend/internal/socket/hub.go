package socket

import (
	"backend/internal/auth"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type Client struct {
	Hub      *Hub
	Conn     *websocket.Conn
	UserID   string
	Username string
	Room     map[string]bool // Subscribed market IDs
	Send     chan []byte
	mu       sync.RWMutex // Read and Write Mutual exexution lock used to manage safe concurrent access to shared resources.
}

type Hub struct {
	Client     map[*Client]bool
	Register   chan *Client
	Unregister chan *Client
	redis      *redis.Client
	jwtSecret  []byte
	mu         sync.RWMutex
}

func NewHub(rdb *redis.Client, jwtSecret string) *Hub {
	return &Hub{
		Client:     make(map[*Client]bool),
		Register:   make(chan *Client),
		Unregister: make(chan *Client),
		redis:      rdb,
		jwtSecret:  []byte(jwtSecret),
	}
}

func (h *Hub) Run(ctx context.Context) {
	go h.listenRedisPubSub(ctx)

	for {
		select {
		case client := <-h.Register:
			h.mu.Lock()
			h.Client[client] = true
			h.mu.Unlock()
			log.Printf("[WS_HUB]:: Client connected: %s (%s)\n", client.Username, client.UserID)

		case client := <-h.Unregister:
			h.mu.Lock()
			if _, exist := h.Client[client]; exist {
				delete(h.Client, client)
				close(client.Send)
				log.Printf("[WS_HUB]:: Client disconnected: %s\n", client.Username)
			}
			h.mu.Unlock()
		}
	}
}

func (h *Hub) listenRedisPubSub(ctx context.Context) {
	pubsub := h.redis.Subscribe(ctx, "market_updates")

	ch := pubsub.Channel()
	for msg := range ch {
		var update struct {
			MarketID string `json:"market_id"`
		}

		if err := json.Unmarshal([]byte(msg.Payload), &update); err != nil {
			continue
		}

		h.mu.RLock()
		for client := range h.Client {
			client.mu.RLock()
			if client.Room[update.MarketID] {
				select {
				case client.Send <- []byte(msg.Payload):
				default:
					close(client.Send)
					h.mu.RUnlock()
					h.Unregister <- client
					h.mu.RLock()
				}
			}
			client.mu.RUnlock()
		}
		h.mu.RUnlock()
	}
}

func (h *Hub) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	tokenStr := r.URL.Query().Get("token")

	if tokenStr == "" {
		http.Error(w, "Authentication token is required", http.StatusUnauthorized)
		return
	}

	claims := &auth.ClaimHandler{}

	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		return h.jwtSecret, nil
	})

	if err != nil || !token.Valid {
		http.Error(w, "Invalid token request.", http.StatusUnauthorized)
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[WS_ERR]:: Upgrade failure: %v\n", err)
		return
	}

	client := &Client{
		Hub:      h,
		Conn:     conn,
		UserID:   claims.UserID,
		Username: claims.Username,
		Send:     make(chan []byte, 256),
		Room:     make(map[string]bool),
	}

	h.Register <- client

	go client.ReadPump()
	go client.WritePump()
}

func (c *Client) ReadPump() {
	defer func() {
		c.Hub.Unregister <- c
		c.Conn.Close()
	}()

	for {
		_, message, err := c.Conn.ReadMessage()
		if err != nil {
			break
		}

		var req struct {
			Action   string `json:"action"`
			MarketID string `json:"market_id"`
		}

		if err := json.Unmarshal(message, &req); err == nil {
			switch req.Action {
			case "subscribe":
				c.mu.Lock()
				c.Room[req.MarketID] = true
				log.Printf("[WS]:: Client %s subscribed to market: %s\n", c.Username, req.MarketID)
				c.mu.Unlock()
			case "unsubscribe":
				c.mu.Lock()
				delete(c.Room, req.MarketID)
				log.Printf("[WS]:: Client %s unsubscribed from market: %s\n", c.Username, req.MarketID)
				c.mu.Unlock()
			}
		}
	}
}

func (c *Client) WritePump() {
	defer func() {
		c.Conn.Close()
	}()

	for message := range c.Send {
		w, err := c.Conn.NextWriter(websocket.TextMessage)
		if err != nil {
			return
		}
		w.Write(message)
		if err := w.Close(); err != nil {
			return
		}
	}

	// Clean close frame after channel is closed
	_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
}
