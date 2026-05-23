# PayFlow Gateway (Python/FastAPI)

REST API gateway that proxies to the Go gRPC payment service.

## Features

- **REST API** — Familiar HTTP/JSON interface for clients
- **Rate Limiting** — Redis-backed sliding window
- **Request Validation** — Pydantic schemas
- **gRPC Translation** — REST ↔ gRPC conversion

## Endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health` | Health check |
| POST | `/payments` | Process payment |
| POST | `/refunds` | Process refund |
| GET | `/transactions/{id}` | Get transaction |
| GET | `/accounts/{id}/transactions` | List transactions |
| POST | `/webhooks` | Register webhook |
| POST | `/convert` | Currency conversion |

## Run

```bash
pip install -r requirements.txt
uvicorn app.main:app --reload --port 8002
```

## Environment

```env
PAYMENT_SERVICE_GRPC=localhost:50051
REDIS_URL=redis://localhost:6379/0
GATEWAY_PORT=8002
```
