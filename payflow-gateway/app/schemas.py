from decimal import Decimal
from typing import Optional, List
from pydantic import BaseModel, Field


class Money(BaseModel):
    currency: str = Field(..., pattern="^[A-Z]{3}$")
    amount: str


class PaymentRequest(BaseModel):
    idempotency_key: Optional[str] = Field(None, max_length=100)
    source_account: str = Field(..., max_length=100)
    destination_account: str = Field(..., max_length=100)
    amount: Money
    description: Optional[str] = Field(None, max_length=255)
    payment_method: str = Field(..., pattern="^(card|bank_transfer|wallet)$")
    metadata: Optional[str] = None
    webhook_url: Optional[str] = None


class PaymentResponse(BaseModel):
    transaction_id: str
    reference: str
    status: str
    amount: Money
    fee: Money
    created_at: str
    completed_at: Optional[str]
    failure_reason: Optional[str]


class RefundRequest(BaseModel):
    original_transaction_id: str
    idempotency_key: Optional[str] = Field(None, max_length=100)
    reason: str = Field(..., max_length=500)
    amount: Optional[Money] = None


class RefundResponse(BaseModel):
    refund_id: str
    reference: str
    status: str
    amount: Money
    created_at: str


class TransactionResponse(BaseModel):
    transaction_id: str
    reference: str
    type: str
    status: str
    source_account: str
    destination_account: str
    amount: str
    fee: str
    currency: str
    description: Optional[str]
    created_at: str
    updated_at: str
    completed_at: Optional[str]
    failure_reason: Optional[str]
    idempotency_key: Optional[str]


class TransactionListRequest(BaseModel):
    account_id: str
    page: int = Field(1, ge=1)
    page_size: int = Field(20, ge=1, le=100)
    status: Optional[str] = None
    start_date: Optional[str] = None
    end_date: Optional[str] = None


class TransactionListResponse(BaseModel):
    transactions: List[TransactionResponse]
    total_count: int
    page: int
    page_size: int


class WebhookRequest(BaseModel):
    account_id: str
    url: str
    events: List[str]
    secret: str


class WebhookResponse(BaseModel):
    webhook_id: str
    status: str
    created_at: str


class CurrencyConversionRequest(BaseModel):
    from_currency: str = Field(..., pattern="^[A-Z]{3}$")
    to_currency: str = Field(..., pattern="^[A-Z]{3}$")
    amount: str


class CurrencyConversionResponse(BaseModel):
    from_currency: str
    to_currency: str
    original_amount: str
    converted_amount: str
    exchange_rate: str
    timestamp: str


class ErrorResponse(BaseModel):
    error: str
    detail: Optional[str] = None
