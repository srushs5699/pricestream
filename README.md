# PriceStream

**Real-Time E-Commerce Price Movement Tracker & Buy-Signal Engine**

> Amazon changes prices 2.5 million times a day. You have no idea when the thing you want hits its lowest point. PriceStream watches every price movement in real time and fires a buy signal the moment it drops.

---

## Architecture

```
Kaggle CSV ──► PySpark batch job ──► signals_seed.json
                                            │
Go ingestor ──► Redis Streams ──► Go consumer ──► DynamoDB ──► GraphQL API ──► React UI
                                                                    ▲
                                                              WebSocket subscriptions
```

| Layer | Technology |
|---|---|
| Real-time ingestion | Go + Redis Streams |
| Buy signal analysis | PySpark (batch seed) |
| Storage | DynamoDB (LocalStack locally, AWS in prod) |
| API | GraphQL (HTTP + WebSocket subscriptions) |
| Frontend | React + Recharts |
| Infrastructure | Terraform (AWS ECS, DynamoDB, ElastiCache) |
| Local stack | Docker Compose |

---

## Quick Start

### 1. (Optional) Download Kaggle dataset

Download any of these and place the CSV at `data/amazon_products.csv`:
- [Amazon Products Sales Dataset 2025](https://www.kaggle.com/datasets/asaniczka/amazon-products-dataset-2023-1-4m-products)
- [Dynamic Pricing Dataset](https://www.kaggle.com/datasets/arashnic/dynamic-pricing-dataset)

Without a CSV, PriceStream generates 20 realistic synthetic products automatically.

### 2. Run the PySpark seed job

```bash
docker compose --profile setup run spark
```

This analyzes the CSV (or generates synthetic data) and writes `data/signals_seed.json`.

### 3. Start the full stack

```bash
docker compose up --build
```

Open **http://localhost:3000**

---

## How it works

**Ingestion**: The Go service reads products from the Kaggle CSV (or synthetic data) and publishes simulated price change events to a Redis Stream at ~1.2 events/second.

**Consumer**: A Go worker reads from the Redis Stream, updates an in-memory product state store, writes price history to DynamoDB, and evaluates the buy signal rule:

> **BUY** if `current_price < moving_average × 0.95` (≥5% drop below 30-day MA)
> **WATCH** if `current_price < moving_average × 0.98` (≥2% drop)

**GraphQL**: A hand-written Go GraphQL server exposes queries, mutations, and WebSocket subscriptions. The React frontend subscribes to `priceUpdated` and `signalFired` for real-time updates without polling.

**PySpark**: A one-shot PySpark job analyzes historical price data from the Kaggle CSV to compute per-product moving averages and volatility scores, outputting `signals_seed.json`. This seeds the Go backend's initial state.

---

## Deploying to AWS

### Prerequisites
- AWS CLI configured
- Terraform ≥ 1.5
- Docker + ECR login

### 1. Provision infrastructure

```bash
cd terraform
terraform init
terraform apply -var="vpc_id=vpc-xxxx" -var='subnet_ids=["subnet-xxxx","subnet-yyyy"]'
```

This creates:
- DynamoDB tables (PriceHistory, Watchlist, Signals)
- ECS Fargate cluster + task definition
- ElastiCache Redis
- ECR repository
- IAM roles with least-privilege DynamoDB access

### 2. Build and push image

```bash
ECR_URL=$(terraform output -raw ecr_repository_url)
docker build -t $ECR_URL:latest ./backend
aws ecr get-login-password | docker login --username AWS --password-stdin $ECR_URL
docker push $ECR_URL:latest
```

### 3. Update ECS service

```bash
aws ecs update-service --cluster pricestream --service pricestream --force-new-deployment
```

---

## API

### GraphQL endpoint
`POST http://localhost:8080/graphql`

### WebSocket endpoint
`ws://localhost:8080/ws`

### Example queries

```graphql
# Get all products with current price and signal
query { products { id name currentPrice movingAverage signal priceChangePercent } }

# Get price history for chart
query { priceHistory(productId: "prod-001") { timestamp price } }

# Get recent buy signals
query { signals(limit: 10) { productName triggerPrice dropPercent triggeredAt } }

# Add to watchlist
mutation {
  addToWatchlist(userId: "user-abc", productId: "prod-001", threshold: 5.0) {
    productId addedAt
  }
}

# Subscribe to live price updates (WebSocket)
subscription { priceUpdated { id name currentPrice signal priceChangePercent } }

# Subscribe to buy signals (WebSocket)
subscription { signalFired { productName triggerPrice dropPercent triggeredAt } }
```

---

## Project structure

```
pricestream/
├── backend/
│   ├── cmd/server/main.go          # Entry point
│   ├── internal/
│   │   ├── ingestor/               # Redis Streams publisher
│   │   ├── consumer/               # Redis Streams consumer + signal engine
│   │   ├── graphql/                # Resolvers, WebSocket server, in-memory store
│   │   └── dynamo/                 # DynamoDB client
│   └── Dockerfile
├── frontend/
│   ├── src/
│   │   ├── components/             # ProductTable, PriceChart, SignalLog, WatchlistPanel
│   │   ├── hooks/                  # usePriceFeed, useWatchlist, usePriceHistory
│   │   └── lib/gql.js              # GraphQL client (HTTP + WebSocket)
│   └── Dockerfile
├── spark/
│   ├── price_analysis.py           # PySpark buy-signal seed job
│   └── Dockerfile
├── terraform/
│   ├── main.tf                     # DynamoDB, ECS, ElastiCache, IAM, ECR
│   ├── variables.tf
│   └── outputs.tf
├── data/                           # CSVs (gitignored) + signals_seed.json
└── docker-compose.yml
```
