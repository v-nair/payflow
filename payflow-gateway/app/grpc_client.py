import grpc
from typing import Optional
from app.config import get_settings
import app.proto.payment_pb2 as payment_pb2
import app.proto.payment_pb2_grpc as payment_pb2_grpc


class PaymentGRPCClient:
    def __init__(self):
        self.settings = get_settings()
        self.channel: Optional[grpc.aio.Channel] = None
        self.stub: Optional[payment_pb2_grpc.PaymentServiceStub] = None
    
    async def connect(self):
        if not self.channel:
            self.channel = grpc.aio.insecure_channel(self.settings.payment_service_grpc)
            self.stub = payment_pb2_grpc.PaymentServiceStub(self.channel)
    
    async def close(self):
        if self.channel:
            await self.channel.close()
    
    async def process_payment(self, request: payment_pb2.PaymentRequest) -> payment_pb2.PaymentResponse:
        await self.connect()
        return await self.stub.ProcessPayment(request)
    
    async def process_refund(self, request: payment_pb2.RefundRequest) -> payment_pb2.RefundResponse:
        await self.connect()
        return await self.stub.ProcessRefund(request)
    
    async def get_transaction(self, request: payment_pb2.TransactionRequest) -> payment_pb2.TransactionResponse:
        await self.connect()
        return await self.stub.GetTransaction(request)
    
    async def list_transactions(self, request: payment_pb2.ListTransactionsRequest) -> payment_pb2.ListTransactionsResponse:
        await self.connect()
        return await self.stub.ListTransactions(request)
    
    async def create_webhook(self, request: payment_pb2.CreateWebhookRequest) -> payment_pb2.WebhookResponse:
        await self.connect()
        return await self.stub.CreateWebhook(request)
    
    async def convert_currency(self, request: payment_pb2.CurrencyConversionRequest) -> payment_pb2.CurrencyConversionResponse:
        await self.connect()
        return await self.stub.ConvertCurrency(request)


# Singleton client
grpc_client = PaymentGRPCClient()
