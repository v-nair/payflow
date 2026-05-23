from contextlib import asynccontextmanager
from typing import Optional

from fastapi import FastAPI, HTTPException, status, Header, Query
from fastapi.middleware.cors import CORSMiddleware

from app.config import get_settings
from app.grpc_client import grpc_client
from app.redis_client import init_redis, close_redis, check_rate_limit
from app.schemas import (
    PaymentRequest, PaymentResponse, RefundRequest, RefundResponse,
    TransactionResponse, TransactionListRequest, TransactionListResponse,
    WebhookRequest, WebhookResponse,
    CurrencyConversionRequest, CurrencyConversionResponse,
    ErrorResponse
)
import app.proto.payment_pb2 as pb2


@asynccontextmanager
async def lifespan(app: FastAPI):
    # Startup
    await init_redis()
    await grpc_client.connect()
    yield
    # Shutdown
    await close_redis()
    await grpc_client.close()


app = FastAPI(
    title="PayFlow Gateway",
    description="REST API gateway for PayFlow payment processing (proxies to Go gRPC service)",
    version="1.0.0",
    lifespan=lifespan
)

app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)


# Helper: Rate limiting
async def rate_limit_check(key: str):
    settings = get_settings()
    allowed, remaining = await check_rate_limit(key, settings.rate_limit_requests, settings.rate_limit_window)
    if not allowed:
        raise HTTPException(
            status_code=429,
            detail=f"Rate limit exceeded. Try again in {remaining} seconds."
        )


# Health check
@app.get("/health")
async def health_check():
    return {"status": "healthy", "service": "payflow-gateway"}


# Payment endpoints
@app.post("/payments", response_model=PaymentResponse)
async def create_payment(
    request: PaymentRequest,
    x_idempotency_key: Optional[str] = Header(None),
    x_forwarded_for: Optional[str] = Header(None),
    user_agent: Optional[str] = Header(None)
):
    # Rate limiting by source account
    await rate_limit_check(f"payment:{request.source_account}")
    
    # Build gRPC request
    grpc_request = pb2.PaymentRequest(
        idempotency_key=x_idempotency_key or request.idempotency_key or "",
        source_account=request.source_account,
        destination_account=request.destination_account,
        amount=pb2.Money(
            currency=request.amount.currency,
            amount=request.amount.amount
        ),
        description=request.description or "",
        payment_method=request.payment_method,
        metadata=request.metadata or "",
        webhook_url=request.webhook_url or "",
        ip_address=x_forwarded_for or "",
        device_info=user_agent or ""
    )
    
    try:
        response = await grpc_client.process_payment(grpc_request)
        return PaymentResponse(
            transaction_id=response.transaction_id,
            reference=response.reference,
            status=response.status,
            amount={"currency": response.amount.currency, "amount": response.amount.amount},
            fee={"currency": response.fee.currency, "amount": response.fee.amount},
            created_at=response.created_at,
            completed_at=response.completed_at if response.completed_at else None,
            failure_reason=response.failure_reason if response.failure_reason else None
        )
    except Exception as e:
        raise HTTPException(
            status_code=status.HTTP_502_BAD_GATEWAY,
            detail=f"Payment service error: {str(e)}"
        )


@app.post("/refunds", response_model=RefundResponse)
async def create_refund(
    request: RefundRequest,
    x_idempotency_key: Optional[str] = Header(None)
):
    grpc_request = pb2.RefundRequest(
        original_transaction_id=request.original_transaction_id,
        idempotency_key=x_idempotency_key or request.idempotency_key or "",
        reason=request.reason,
        amount=pb2.Money(
            currency=request.amount.currency,
            amount=request.amount.amount
        ) if request.amount else None
    )
    
    try:
        response = await grpc_client.process_refund(grpc_request)
        return RefundResponse(
            refund_id=response.refund_id,
            reference=response.reference,
            status=response.status,
            amount={"currency": response.amount.currency, "amount": response.amount.amount},
            created_at=response.created_at
        )
    except Exception as e:
        raise HTTPException(
            status_code=status.HTTP_502_BAD_GATEWAY,
            detail=f"Payment service error: {str(e)}"
        )


@app.get("/transactions/{transaction_id}", response_model=TransactionResponse)
async def get_transaction(transaction_id: str):
    grpc_request = pb2.TransactionRequest(transaction_id=transaction_id)
    
    try:
        response = await grpc_client.get_transaction(grpc_request)
        return TransactionResponse(
            transaction_id=response.transaction_id,
            reference=response.reference,
            type=response.type,
            status=response.status,
            source_account=response.source_account,
            destination_account=response.destination_account,
            amount=response.amount,
            fee=response.fee,
            currency=response.currency,
            description=response.description,
            created_at=response.created_at,
            updated_at=response.updated_at,
            completed_at=response.completed_at if response.completed_at else None,
            failure_reason=response.failure_reason if response.failure_reason else None,
            idempotency_key=response.idempotency_key if response.idempotency_key else None
        )
    except Exception as e:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=f"Transaction not found: {str(e)}"
        )


@app.get("/accounts/{account_id}/transactions", response_model=TransactionListResponse)
async def list_transactions(
    account_id: str,
    page: int = Query(1, ge=1),
    page_size: int = Query(20, ge=1, le=100),
    status: Optional[str] = Query(None),
    start_date: Optional[str] = Query(None),
    end_date: Optional[str] = Query(None)
):
    grpc_request = pb2.ListTransactionsRequest(
        account_id=account_id,
        page=page,
        page_size=page_size,
        status=status or "",
        start_date=start_date or "",
        end_date=end_date or ""
    )
    
    try:
        response = await grpc_client.list_transactions(grpc_request)
        transactions = [
            TransactionResponse(
                transaction_id=t.transaction_id,
                reference=t.reference,
                type=t.type,
                status=t.status,
                source_account=t.source_account,
                destination_account=t.destination_account,
                amount=t.amount,
                fee=t.fee,
                currency=t.currency,
                description=t.description,
                created_at=t.created_at,
                updated_at=t.updated_at,
                completed_at=t.completed_at if t.completed_at else None,
                failure_reason=t.failure_reason if t.failure_reason else None,
                idempotency_key=t.idempotency_key if t.idempotency_key else None
            )
            for t in response.transactions
        ]
        return TransactionListResponse(
            transactions=transactions,
            total_count=response.total_count,
            page=response.page,
            page_size=response.page_size
        )
    except Exception as e:
        raise HTTPException(
            status_code=status.HTTP_502_BAD_GATEWAY,
            detail=f"Payment service error: {str(e)}"
        )


@app.post("/webhooks", response_model=WebhookResponse)
async def create_webhook(request: WebhookRequest):
    grpc_request = pb2.CreateWebhookRequest(
        account_id=request.account_id,
        url=request.url,
        events=request.events,
        secret=request.secret
    )
    
    try:
        response = await grpc_client.create_webhook(grpc_request)
        return WebhookResponse(
            webhook_id=response.webhook_id,
            status=response.status,
            created_at=response.created_at
        )
    except Exception as e:
        raise HTTPException(
            status_code=status.HTTP_502_BAD_GATEWAY,
            detail=f"Payment service error: {str(e)}"
        )


@app.post("/convert", response_model=CurrencyConversionResponse)
async def convert_currency(request: CurrencyConversionRequest):
    grpc_request = pb2.CurrencyConversionRequest(
        from_currency=request.from_currency,
        to_currency=request.to_currency,
        amount=request.amount
    )
    
    try:
        response = await grpc_client.convert_currency(grpc_request)
        return CurrencyConversionResponse(
            from_currency=response.from_currency,
            to_currency=response.to_currency,
            original_amount=response.original_amount,
            converted_amount=response.converted_amount,
            exchange_rate=response.exchange_rate,
            timestamp=response.timestamp
        )
    except Exception as e:
        raise HTTPException(
            status_code=status.HTTP_502_BAD_GATEWAY,
            detail=f"Payment service error: {str(e)}"
        )
