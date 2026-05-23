# PayFlow Service (Go gRPC)

High-performance payment processing core written in Go.

## Features

- **gRPC API** — Binary protocol with streaming support
- **Idempotency** — Database-level guarantees for exact-once processing
- **Multi-currency** — Decimal precision with FX conversion
- **Webhook delivery** — Async via RabbitMQ with retry logic
- **Double-entry** — Every transaction balanced (debit = credit)

## Structure

```
cmd/server/          # Main entry point
internal/
  config/            # Environment configuration
  db/                # Migrations
  models/            # Data models
  service/           # Business logic + gRPC handlers
proto/               # Protocol buffer definitions
```

## Build & Run

```bash
# Generate protobuf
cd proto
protoc --go_out=. --go_opt=paths=source_relative \
       --go-grpc_out=. --go-grpc_opt=paths=source_relative \
       payment.proto

# Build
go build -o server cmd/server/main.go

# Run
./server
```

## Environment

```env
DATABASE_URL=postgres://payflow:payflow@localhost:5432/payflow?sslmode=disable
GRPC_PORT=50051
RABBITMQ_URL=amqp://guest:guest@localhost:5672/
```

## gRPC Methods

| Method | Input | Output |
|--------|-------|--------|
| ProcessPayment | PaymentRequest | PaymentResponse |
| ProcessRefund | RefundRequest | RefundResponse |
| GetTransaction | TransactionRequest | TransactionResponse |
| ListTransactions | ListTransactionsRequest | ListTransactionsResponse |
| CreateWebhook | CreateWebhookRequest | WebhookResponse |
| ConvertCurrency | CurrencyConversionRequest | CurrencyConversionResponse |

## Testing

```bash
go test ./...
```
