# PayFlow

**Hybrid Payment Processing Platform** — Go gRPC microservice with Python REST gateway. Demonstrates polyglot microservices architecture.

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                     Client Applications                      │
│                    (Web, Mobile, POS)                        │
└─────────────────────┬───────────────────────────────────────┘
                      │ HTTP/REST
                      ▼
┌─────────────────────────────────────────────────────────────┐
│  PayFlow Gateway (Python/FastAPI)                            │
│  - Authentication & Rate Limiting                             │
│  - Request Validation                                         │
│  - REST ↔ gRPC Translation                                    │
│  - Redis Caching                                              │
└─────────────────────┬───────────────────────────────────────┘
                      │ gRPC
                      ▼
┌─────────────────────────────────────────────────────────────┐
│  PayFlow Service (Go)                                        │
│  - Payment Processing Core                                    │
│  - Double-entry Ledger                                        │
│  - Idempotency Guarantees                                     │
│  - Async Webhook Delivery (RabbitMQ)                          │
│  - Multi-currency Support                                     │
└─────────────────────┬───────────────────────────────────────┘
                      │
         ┌────────────┼────────────┐
         ▼            ▼            ▼
    PostgreSQL    RabbitMQ      Redis
     (Ledger)    (Webhooks)    (Cache)
```

## Why This Architecture?

| Layer | Language | Responsibility |
|-------|----------|----------------|
| **Gateway** | Python | Fast iteration, rich ecosystem (auth, validation), REST API |
| **Core Service** | Go | High performance, memory safety, concurrency for payment processing |
| **Message Queue** | Go/RabbitMQ | Reliable async webhook delivery with retry logic |
| **Database** | PostgreSQL | ACID compliance for financial transactions |

This demonstrates how to choose the right tool for each job while maintaining clean boundaries.

## Features

1. **Idempotent Payments** — Same idempotency key = same result, guaranteed
2. **Double-entry Bookkeeping** — Every payment has balanced debit/credit
3. **Webhook System** — Async delivery with RabbitMQ retry queue
4. **Multi-currency** — Real-time FX conversion
5. **Rate Limiting** — Redis-backed sliding window per account
6. **Refund Support** — Full and partial refunds with reference tracking
7. **gRPC + REST** — Internal services use gRPC, external uses REST

## Quick Start

```bash
# Start infrastructure
docker-compose up -d

# The services will start:
# - Payment Service (Go gRPC): localhost:50051
# - Gateway (Python REST): localhost:8002
# - PostgreSQL: localhost:5433
# - Redis: localhost:6380
# - RabbitMQ: localhost:5672 (management: 15672)
```

## API Examples

### Process Payment
```bash
curl -X POST http://localhost:8002/payments \
  -H "Content-Type: application/json" \
  -H "X-Idempotency-Key: txn-123-unique" \
  -d '{
    "source_account": "acc_123",
    "destination_account": "acc_456",
    "amount": {"currency": "CAD", "amount": "150.00"},
    "payment_method": "card",
    "description": "Invoice #1234"
  }'
```

### Convert Currency
```bash
curl -X POST http://localhost:8002/convert \
  -H "Content-Type: application/json" \
  -d '{
    "from_currency": "CAD",
    "to_currency": "USD",
    "amount": "1000.00"
  }'
```

### Get Transaction
```bash
curl http://localhost:8002/transactions/{transaction_id}
```

## Tech Stack

| Component | Technology |
|-----------|-----------|
| Core Service | Go 1.21, gRPC |
| Gateway | Python 3.11, FastAPI |
| Database | PostgreSQL 15 |
| Message Queue | RabbitMQ 3 |
| Cache | Redis 7 |
| Protocol Buffers | proto3 |

## Cost

$0 — All infrastructure runs locally via Docker Compose.

## What This Demonstrates

- **Microservice boundaries**: Gateway handles auth/validation, core handles business logic
- **gRPC efficiency**: Binary protocol, strong typing, streaming support
- **Idempotency patterns**: Exactly-once processing semantics
- **Polyglot persistence**: Go for performance-critical paths, Python for flexibility
- **Event-driven async**: RabbitMQ for reliable webhook delivery

## Interview Talking Points

1. **Why Go for core?** — GC pause times matter for payment latency; Go's goroutines handle concurrent transactions efficiently
2. **Why Python for gateway?** — Faster iteration, rich middleware ecosystem, developer productivity
3. **Idempotency implementation** — Database UNIQUE constraint on idempotency_key, returned on subsequent calls
4. **gRPC vs REST internally** — Binary (faster), streaming (server push), code generation (type safety)

## Next Steps

See `payflow-service/` and `payflow-gateway/` directories for detailed READMEs.
