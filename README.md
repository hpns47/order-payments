# Order & Payment Microservices Platform

**Course:** Advanced Programming 2  
**Assignment 3:** Event-Driven Architecture with Message Queues

---

## Architecture Overview

```
┌──────────────────────────────────────────────────────────────────────────┐
│                        Client (Browser / curl)                           │
└──────────────────────────────┬───────────────────────────────────────────┘
                               │ REST (HTTP/1.1)
                               ▼
┌──────────────────────────────────────────────────────────────────────────┐
│                       Order Service  :8081                               │
│  ┌─────────────┐  ┌────────────────┐  ┌──────────────────────────────┐  │
│  │ HTTP Handler│  │   Use Case     │  │   Postgres Repository        │  │
│  │  (Gin REST) │─▶│ (Business Logic│─▶│     order_db :5432           │  │
│  └─────────────┘  └────────────────┘  └──────────────────────────────┘  │
│         │                                        │ pg_notify              │
│         │ gRPC ProcessPayment                    │ (LISTEN/NOTIFY)        │
│         ▼                                        ▼                        │
│  ┌──────────────┐                  ┌───────────────────────────────────┐  │
│  │ gRPC Client  │                  │  gRPC Server :50052               │  │
│  │ (payment)    │                  │  SubscribeToOrderUpdates stream   │  │
│  └──────────────┘                  └───────────────────────────────────┘  │
└────────────┬─────────────────────────────────────────────────────────────┘
             │ gRPC (HTTP/2)  :50051
             ▼
┌──────────────────────────────────────────────────────────────────────────┐
│                Payment Service  :8082 (REST) / :50051 (gRPC)            │
│  ┌─────────────────┐  ┌────────────────┐  ┌───────────────────────────┐ │
│  │  gRPC Handler   │  │   Use Case     │  │  Postgres Repository      │ │
│  │ ProcessPayment  │─▶│ (Authorize /   │─▶│    payment_db :5432       │ │
│  └─────────────────┘  │  Decline)      │  └───────────────────────────┘ │
│                        └───────┬────────┘                                │
│                                │ PublishPaymentEvent (after DB commit)   │
│                                ▼                                          │
│                   ┌─────────────────────────┐                            │
│                   │  RabbitMQ Publisher      │                            │
│                   │  queue: payment.completed│                            │
│                   └─────────────────────────┘                            │
└──────────────────────────────────────────────────────────────────────────┘
                               │
                               │ AMQP :5672
                               ▼
┌──────────────────────────────────────────────────────────────────────────┐
│               RabbitMQ  :5672 (AMQP) / :15672 (Management UI)           │
│  ┌────────────────────────────────────────────────────────────────────┐  │
│  │  Exchange: payment.dlx (DLX)    Queue: payment.completed.dlq      │  │
│  │  Queue: payment.completed (durable, x-dead-letter-exchange=dlx)   │  │
│  └────────────────────────────────────────────────────────────────────┘  │
└──────────────────────────────────────────────────────────────────────────┘
                               │ AMQP consume
                               ▼
┌──────────────────────────────────────────────────────────────────────────┐
│                     Notification Service                                 │
│  ┌──────────────────────────────────────────────────────────────────┐    │
│  │  RabbitMQ Consumer                                               │    │
│  │  • Manual ACK (autoAck: false)                                   │    │
│  │  • Idempotency store (in-memory map by event_id)                 │    │
│  │  • DLQ routing after 3 failed attempts                           │    │
│  │  • Graceful shutdown via os/signal                               │    │
│  └──────────────────────────────────────────────────────────────────┘    │
│                                                                           │
│  Output: [Notification] Sent email to user@example.com for Order #...    │
└──────────────────────────────────────────────────────────────────────────┘
```

---

## Event Flow

```
POST /orders  →  Order Service  →  gRPC ProcessPayment  →  Payment Service
                                                                │
                                                       DB commit (Authorized)
                                                                │
                                                       Publish to RabbitMQ
                                                       queue: payment.completed
                                                                │
                                                       Notification Service
                                                       consumes message
                                                                │
                                              [Notification] Sent email to
                                              user@example.com for Order #X
```

---

## Idempotency Strategy

The Notification Service uses an **in-memory map** (`map[string]struct{}`) protected by a `sync.Mutex` to track processed event IDs.

- Every `PaymentEvent` carries an `event_id` equal to the payment's UUID (generated once at processing time).
- Before processing a message, the consumer checks if `event_id` is already in the store.
- If found → the message is `Ack`'ed immediately without printing the notification (duplicate suppressed).
- If not found → the notification is printed, then `event_id` is stored and the message is `Ack`'ed.

This guarantees that even if RabbitMQ redelivers the same message (e.g., after a crash before ACK), the email log appears exactly once.

---

## ACK Logic

Auto-acknowledge is **disabled** (`autoAck: false`). The flow for each delivery:

| Scenario | Action |
|---|---|
| Unmarshal error (malformed JSON) | `Nack(requeue=false)` → routed to DLQ |
| Duplicate `event_id` | `Ack` (discard silently) |
| Simulated permanent failure (`order_id = "fail-order"`) | `Nack(requeue=true)` up to 3 attempts, then `Nack(requeue=false)` → DLQ |
| Successful processing | Log notification → `Ack` |

A message is only acknowledged **after** the log line is successfully printed. If the service crashes between receiving and printing, RabbitMQ redelivers to the next available consumer (at-least-once delivery).

---

## Dead Letter Queue (DLQ)

The broker is configured with:
- **DLX** (`payment.dlx`): a durable direct exchange
- **DLQ** (`payment.completed.dlq`): a durable queue bound to the DLX
- **Main queue** (`payment.completed`): declares `x-dead-letter-exchange: payment.dlx`

When a message is `Nack`'d with `requeue=false`, RabbitMQ automatically moves it to the DLQ. To demonstrate: send an order with `order_id = "fail-order"` — the consumer will retry 3 times and then route the message to the DLQ, visible in the RabbitMQ Management UI at `http://localhost:15672`.

---

## Project Structure

```
order-payment-platform/
├── proto-repo/                        # .proto source files
├── contracts-repo/                    # generated Go code (pb.go)
├── order-service/
│   ├── cmd/main.go
│   └── internal/
│       ├── domain/order.go
│       ├── usecase/order_usecase.go
│       ├── repository/
│       └── transport/
├── payment-service/
│   ├── cmd/main.go                    # Graceful shutdown + RabbitMQ setup
│   └── internal/
│       ├── domain/
│       │   ├── payment.go
│       │   └── event.go               # PaymentEvent + EventPublisher interface
│       ├── messaging/
│       │   └── rabbitmq_publisher.go  # RabbitMQ producer (Infrastructure layer)
│       ├── usecase/payment_usecase.go # Calls publisher after DB commit
│       ├── repository/
│       └── transport/
├── notification-service/              # NEW — Assignment 3
│   ├── cmd/main.go                    # os/signal graceful shutdown
│   ├── Dockerfile
│   └── internal/
│       ├── domain/event.go            # PaymentEvent (decoupled from other services)
│       └── consumer/
│           └── rabbitmq_consumer.go   # Manual ACKs, idempotency, DLQ
├── init-db/setup.sql
└── docker-compose.yml
```

---

## Running the System

```bash
docker compose up --build
```

| Service | Port | Purpose |
|---|---|---|
| Order REST | `8081` | Create / query orders |
| Payment REST | `8082` | Query payment status |
| Payment gRPC | `50051` | Internal (Order→Payment) |
| Order gRPC Stream | `50052` | Real-time order updates |
| PostgreSQL | `5436` | Persistent storage |
| RabbitMQ AMQP | `5672` | Message broker |
| RabbitMQ UI | `15672` | Management console (guest/guest) |

---

## Environment Variables

| Variable | Service | Default |
|---|---|---|
| `DB_HOST` | order, payment | `localhost` |
| `DB_PORT` | order, payment | `5432` |
| `DB_USER` | order, payment | `postgres` |
| `DB_PASSWORD` | order, payment | `1234` |
| `DB_NAME` | order, payment | `order_db` / `payment_db` |
| `PAYMENT_GRPC_ADDR` | order | `localhost:50051` |
| `RABBITMQ_URL` | payment, notification | `amqp://guest:guest@localhost:5672/` |
