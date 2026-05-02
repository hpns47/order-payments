# Order & Payment Microservices Platform

**Course:** Advanced Programming 2  
**Assignment 2:** gRPC Migration & Contract-First Development

---

## Repository Links

| Repository | Purpose |
|---|---|
| 🔷 **Proto Repo** (`proto-repo/`) | Contains only `.proto` source files. Defines all service contracts. |
| 🟩 **Contracts Repo** (`contracts-repo/`) | Auto-generated `*.pb.go` files consumed by services via `go get`. |

> Both repositories live inside this monorepo for local development. In production, they would be separate GitHub repositories, and the GitHub Action in `proto-repo/.github/workflows/generate.yml` would automatically push generated code to the contracts repo on every push to `main`.

---

## Architecture Overview

```
┌────────────────────────────────────────────────────────────────────── ┐
│                        Client (Browser / curl)                         │
└────────────────────────┬───────────────────────────────────────────────┘
                         │ REST (HTTP/1.1)
                         ▼
┌────────────────────────────────────────────────────────────────────────┐
│                    Order Service  :8081                                │
│  ┌─────────────┐  ┌────────────────┐  ┌──────────────────────────┐   │
│  │ HTTP Handler│  │   Use Case     │  │   Postgres Repository    │   │
│  │  (Gin REST) │─▶│ (Business Logic│─▶│     order_db :5436       │   │
│  └─────────────┘  └────────────────┘  └──────────────────────────┘   │
│         │                                        │ pg_notify            │
│         │ gRPC ProcessPayment                    │ (LISTEN/NOTIFY)      │
│         ▼                                        ▼                      │
│  ┌──────────────┐                  ┌─────────────────────────────────┐ │
│  │ gRPC Client  │                  │  gRPC Server :50052             │ │
│  │ (payment)    │                  │  SubscribeToOrderUpdates stream │ │
│  └──────────────┘                  └─────────────────────────────────┘ │
└────────┬───────────────────────────────────────────────────────────────┘
         │ gRPC (HTTP/2)  :50051
         ▼
┌────────────────────────────────────────────────────────────────────────┐
│                   Payment Service  :8082  (REST) / :50051 (gRPC)      │
│  ┌─────────────────┐  ┌────────────────┐  ┌───────────────────────┐  │
│  │  gRPC Handler   │  │   Use Case     │  │  Postgres Repository  │  │
│  │ ProcessPayment  │─▶│ (Authorize/    │─▶│    payment_db :5436   │  │
│  └─────────────────┘  │  Decline)      │  └───────────────────────┘  │
│                        └────────────────┘                              │
└────────────────────────────────────────────────────────────────────────┘
         │
         ▼
┌────────────────────────────────────────────────────────────────────────┐
│        Test Client (test-client/)                                      │
│   gRPC stream subscriber → connects to Order Service :50052            │
│   Receives real-time OrderStatusUpdate events from DB NOTIFY           │
└────────────────────────────────────────────────────────────────────────┘
```

### Contract-First Workflow

```
proto-repo/               contracts-repo/
  payment/payment.proto  ─→  payment/payment.pb.go
  order/order.proto      ─→  payment/payment_grpc.pb.go
                         ─→  order/order.pb.go
  .github/workflows/     ─→  order/order_grpc.pb.go
    generate.yml
  (GitHub Action pushes
   generated code here
   automatically on push)
```

---

## Project Structure

```
order-payment-platform/
├── proto-repo/                        # Repository A: .proto source files
│   ├── payment/payment.proto
│   ├── order/order.proto
│   └── .github/workflows/generate.yml  # GitHub Action for remote generation
│
├── contracts-repo/                    # Repository B: generated Go code
│   ├── go.mod  (module github.com/hpns47/contracts)
│   ├── payment/payment.pb.go
│   ├── payment/payment_grpc.pb.go
│   ├── order/order.pb.go
│   └── order/order_grpc.pb.go
│
├── order-service/
│   ├── .env
│   ├── cmd/main.go                    # Composition root, starts REST+gRPC
│   └── internal/
│       ├── domain/order.go            # Entity + Repository & PaymentClient interfaces
│       ├── usecase/order_usecase.go   # Business logic (UNCHANGED from A1)
│       ├── repository/
│       │   ├── order.go               # PostgreSQL adapter
│       │   └── payment_grpc_client.go # gRPC adapter (replaces REST client)
│       └── transport/
│           ├── http/handler.go        # REST handlers (UNCHANGED from A1)
│           └── grpc/handler.go        # SubscribeToOrderUpdates stream server
│
├── payment-service/
│   ├── .env
│   ├── cmd/main.go                    # Runs HTTP :8082 + gRPC :50051 concurrently
│   └── internal/
│       ├── domain/payment.go
│       ├── usecase/payment_usecase.go # Business logic (UNCHANGED from A1)
│       ├── repository/payment.go
│       └── transport/
│           ├── http/handler.go        # GET /payments/:id REST (unchanged)
│           └── grpc/handler.go        # ProcessPayment gRPC server
│
├── test-client/
│   └── main.go                        # gRPC streaming subscriber demo
│
├── init-db/setup.sql                  # Schema + pg_notify trigger
└── docker-compose.yml
```

---

## Environment Variables

### `order-service/.env`
| Variable | Default | Description |
|---|---|---|
| `DB_HOST` | `localhost` | PostgreSQL host |
| `DB_PORT` | `5436` | PostgreSQL port |
| `DB_USER` | `postgres` | DB username |
| `DB_PASSWORD` | `1234` | DB password |
| `DB_NAME` | `order_db` | Database name |
| `PAYMENT_GRPC_ADDR` | `localhost:50051` | Payment Service gRPC address |
| `ORDER_GRPC_PORT` | `50052` | Port for Order streaming gRPC server |

### `payment-service/.env`
| Variable | Default | Description |
|---|---|---|
| `DB_HOST` | `localhost` | PostgreSQL host |
| `DB_PORT` | `5436` | PostgreSQL port |
| `DB_USER` | `postgres` | DB username |
| `DB_PASSWORD` | `1234` | DB password |
| `DB_NAME` | `payment_db` | Database name |
| `PAYMENT_GRPC_PORT` | `50051` | Payment gRPC server port |

---

---

## 🚀 One-Command Demo

To verify all assignment requirements (gRPC comms, Streaming, Interceptor, Docker, Postgres Notify) automatically, run:

```bash
./demo.sh
```

This script will:
1.  **Orchestrate** the entire system using `docker-compose`.
2.  **Verify** the REST-to-gRPC synchronous bridge.
3.  **Confirm** the gRPC Logging Interceptor is active.
4.  **Demonstrate** live Server-Side Streaming driven by PostgreSQL triggers.
5.  **Test** gRPC error code mapping for declined payments.

---

## 🐳 Docker Deployment

The system is fully containerized. To run it manually:

```bash
docker compose up --build -d
```

| Service | Port | Internal Communication |
|---|---|---|
| Order REST | `8081` | External clients |
| Order gRPC Stream | `50052` | External subscribers |
| Payment gRPC | `50051` | Order Service (Internal) |
| Payment REST | `8082` | Monitoring/Queries |
| PostgreSQL | `5436` | Persistent Storage |

