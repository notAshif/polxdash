# Polxdosh Desk 🖥️

A sleek, premium, and minimalist trading dashboard designed to sync and monitor active **Polymarket** prediction topics, live pricing feeds, and real-time wallet portfolios. Built on a Go (Golang) backend and a React (Vite) frontend with a clean, glassmorphic UI layout using the Beui component guidelines.

---

## 🏛️ Project Architecture

```mermaid
graph TD
    A[React Frontend] <-->|HTTP / JWT| B[Go REST API]
    A <-->|WebSocket Stream| C[Go WS Hub]
    B <-->|Query Synced Data| D[(PostgreSQL)]
    B <-->|Live Token Balances| E[Polygon Mainnet RPC]
    B <-->|Fetch Positions| F[Polymarket Data API]
    G[Oracle Feed Ticker] -->|Swing Pricing| H[(Redis Cache)]
    C <-->|Pub/Sub Pricing| H
    B <-->|Save Price Hashes| H
```

---

## ⚡ Core Features

*   **Gamma Catalog Sync**: Connects to `gamma-api.polymarket.com` at startup, categorizes active prediction markets (Crypto, Tech, Politics, Pop Culture, Science), and records them in PostgreSQL.
*   **Dynamic WebSocket Oracle**: Background oracle feed ticker swings Yes/No prices randomly every 5 seconds, updates a Redis Cache hash, and broadcasts live feeds to subscribed frontend dashboard clients.
*   **Dual-Chain Identity**: Authenticates both Solana and EVM/Polygon addresses via Phantom Connect signature challenges:
    *   **Solana mode**: Validates using Ed25519 signature validation (falls back to local Postgres database mock balances for virtual demo registers).
    *   **EVM/Polygon mode**: Recovers addresses using Keccak-256 and Secp256k1 signature validation.
*   **Real On-Chain Portfolios**: Automatically detects connected EVM addresses (`0x905Dc...`) to query their live Polygon USDC balance and Polymarket positions in real-time, matching your exact official Polymarket account profile!
*   **Minimalist Design**: Replaced legacy matrix styling with zinc tones, sleek overlays, thin borders, and stateful button micro-animations.

---

## 🚀 Getting Started

### 📋 Prerequisites
Ensure you have the following installed on your machine:
*   [Go](https://go.dev/doc/install) (v1.21+)
*   [Bun](https://bun.sh/) or [Node.js](https://nodejs.org/)
*   [Docker Desktop](https://www.docker.com/products/docker-desktop/)

---

### 1. Backend Setup (`/backend`)

1.  **Start Database Containers**:
    Spin up your local PostgreSQL and Redis servers using Docker:
    ```powershell
    # Spin up PostgreSQL (mapping to port 5434 to avoid conflicts)
    docker run -d --name postgres-local -e POSTGRES_USER=user -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=polydb -p 5434:5432 postgres:17

    # Spin up Redis
    docker run -d --name redis-local -p 6379:6379 redis:alpine
    ```

2.  **Configure Environment Variables**:
    Create a `.env` file in the `backend/` directory:
    ```env
    PORT=3001
    DATABASE_URL=postgres://user:postgres@localhost:5434/polydb?sslmode=disable
    REDIS_URL=localhost:6379
    JWT_SECRET=super-secret-jwt-key
    ```

3.  **Run Migrations**:
    Apply the database schema schemas locally:
    ```powershell
    go run scratch/migrate.go
    ```

4.  **Build and Run the Server**:
    ```powershell
    # Compile Go binary
    go build -o main.exe cmd/main.go

    # Run executable
    ./main.exe
    ```

---

### 2. Frontend Setup (`/frontend`)

1.  **Install Dependencies**:
    ```powershell
    bun install
    ```

2.  **Start Development Server**:
    ```powershell
    bun run dev
    ```

3.  **Access the Dashboard**:
    Open [http://localhost:5173](http://localhost:5173) in your browser.

---

## 🛠️ Tech Stack & Key Libraries

### Backend (Go)
*   `github.com/jackc/pgx/v5`: PostgreSQL driver with connection pooling.
*   `github.com/redis/go-redis/v9`: Redis client wrapper.
*   `github.com/ethereum/go-ethereum/crypto`: Secp256k1 cryptographic recovery signature check.
*   `github.com/gorilla/websocket`: High-performance WebSocket upgrade connections.

### Frontend (React/TypeScript)
*   `motion/react`: Smooth, spring-based micro-animations and layouts.
*   `@phantom/react-sdk`: Multi-chain provider support (Ethereum, Solana, Sui).
*   `lucide-react`: UI icon set.
