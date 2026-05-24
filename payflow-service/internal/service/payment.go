package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/rabbitmq/amqp091-go"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payflow-service/internal/models"
	pb "payflow-service/proto"
)

type PaymentService struct {
	db       *sql.DB
	ramqp    *amqp091.Connection
	pb.UnimplementedPaymentServiceServer
}

func NewPaymentService(db *sql.DB, amqp *amqp091.Connection) *PaymentService {
	svc := &PaymentService{db: db, ramqp: amqp}
	
	// Start webhook retry worker if RabbitMQ is available
	if amqp != nil {
		go svc.startWebhookRetryWorker()
	}
	
	return svc
}

// LoggingInterceptor is a gRPC middleware for logging
func LoggingInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	start := time.Now()
	resp, err := handler(ctx, req)
	log.Printf("[%s] %v duration=%v error=%v", info.FullMethod, req, time.Since(start), err)
	return resp, err
}

func (s *PaymentService) ProcessPayment(ctx context.Context, req *pb.PaymentRequest) (*pb.PaymentResponse, error) {
	// Check idempotency
	if req.IdempotencyKey != "" {
		existing, err := s.getTransactionByIdempotencyKey(ctx, req.IdempotencyKey)
		if err != nil {
			return nil, status.Error(codes.Internal, "database error")
		}
		if existing != nil {
			return s.transactionToProto(existing), nil
		}
	}

	// Calculate fee
	amount, _ := decimal.NewFromString(req.Amount.Amount)
	fee := calculateFee(amount, req.PaymentMethod)

	// Create transaction
	txn := &models.Transaction{
		Reference:          generateReference(),
		Type:               "payment",
		Status:             "pending",
		SourceAccount:      req.SourceAccount,
		DestinationAccount: req.DestinationAccount,
		Amount:             amount,
		Fee:                fee,
		Currency:           req.Amount.Currency,
		Description:        req.Description,
		PaymentMethod:      req.PaymentMethod,
		IdempotencyKey:     nullString(req.IdempotencyKey),
		WebhookURL:         nullString(req.WebhookUrl),
		IPAddress:          nullString(req.IpAddress),
		DeviceInfo:         nullString(req.DeviceInfo),
		Metadata:           req.Metadata,
	}

	if err := s.insertTransaction(ctx, txn); err != nil {
		return nil, status.Error(codes.Internal, "failed to create transaction")
	}

	// Process asynchronously (simulate payment processing)
	go s.processPaymentAsync(txn)

	return s.transactionToProto(txn), nil
}

func (s *PaymentService) processPaymentAsync(txn *models.Transaction) {
	// Simulate processing delay
	time.Sleep(100 * time.Millisecond)

	// Validate and process
	ctx := context.Background()
	newStatus := "completed"
	
	// Simulate validation failure for certain patterns
	if txn.Amount.GreaterThan(decimal.NewFromInt(100000)) {
		newStatus = "failed"
		txn.FailureReason = "Amount exceeds maximum limit"
	}

	err := s.updateTransactionStatus(ctx, txn.ID, newStatus, txn.FailureReason)
	if err != nil {
		log.Printf("Failed to update transaction: %v", err)
		return
	}

	// Send webhook
	if txn.WebhookURL.Valid && txn.WebhookURL.String != "" {
		s.sendWebhookNotification(txn, newStatus)
	}

	// Publish to RabbitMQ if available
	if s.ramqp != nil {
		s.publishToQueue(txn, newStatus)
	}
}

func (s *PaymentService) ProcessRefund(ctx context.Context, req *pb.RefundRequest) (*pb.RefundResponse, error) {
	// Get original transaction
	original, err := s.getTransaction(ctx, req.OriginalTransactionId)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "original transaction not found")
		}
		return nil, status.Error(codes.Internal, "database error")
	}

	if original.Status != "completed" {
		return nil, status.Error(codes.FailedPrecondition, "can only refund completed transactions")
	}

	// Check idempotency
	if req.IdempotencyKey != "" {
		existing, err := s.getTransactionByIdempotencyKey(ctx, req.IdempotencyKey)
		if err != nil {
			return nil, status.Error(codes.Internal, "database error")
		}
		if existing != nil {
			return s.refundToProto(existing), nil
		}
	}

	// Calculate refund amount
	refundAmount := original.Amount
	if req.Amount != nil && req.Amount.Amount != "" {
		refundAmount, _ = decimal.NewFromString(req.Amount.Amount)
		if refundAmount.GreaterThan(original.Amount) {
			return nil, status.Error(codes.InvalidArgument, "refund amount exceeds original")
		}
	}

	// Create refund transaction
	refund := &models.Transaction{
		Reference:          generateReference(),
		Type:               "refund",
		Status:             "pending",
		SourceAccount:      original.DestinationAccount, // Reverse
		DestinationAccount: original.SourceAccount,      // Reverse
		Amount:             refundAmount,
		Fee:                decimal.Zero,
		Currency:           original.Currency,
		Description:        fmt.Sprintf("Refund: %s", req.Reason),
		IdempotencyKey:     nullString(req.IdempotencyKey),
		Metadata:           fmt.Sprintf(`{"original_txn":"%s","reason":"%s"}`, original.ID, req.Reason),
	}

	if err := s.insertTransaction(ctx, refund); err != nil {
		return nil, status.Error(codes.Internal, "failed to create refund")
	}

	// Process asynchronously
	go s.processPaymentAsync(refund)

	return s.refundToProto(refund), nil
}

func (s *PaymentService) GetTransaction(ctx context.Context, req *pb.TransactionRequest) (*pb.TransactionResponse, error) {
	txn, err := s.getTransaction(ctx, req.TransactionId)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "transaction not found")
		}
		return nil, status.Error(codes.Internal, "database error")
	}

	return s.fullTransactionToProto(txn), nil
}

func (s *PaymentService) ListTransactions(ctx context.Context, req *pb.ListTransactionsRequest) (*pb.ListTransactionsResponse, error) {
	query := `
		SELECT id, reference, type, status, source_account, destination_account,
		       amount, fee, currency, description, created_at, completed_at, failure_reason,
		       idempotency_key
		FROM transactions 
		WHERE (source_account = $1 OR destination_account = $1)`
	
	args := []interface{}{req.AccountId}
	argIdx := 2

	if req.Status != "" {
		query += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}

	if req.StartDate != "" {
		query += fmt.Sprintf(" AND created_at >= $%d", argIdx)
		args = append(args, req.StartDate)
		argIdx++
	}

	if req.EndDate != "" {
		query += fmt.Sprintf(" AND created_at <= $%d", argIdx)
		args = append(args, req.EndDate)
		argIdx++
	}

	// Get count
	countQuery := "SELECT COUNT(*) FROM (" + query + ") as count_query"
	var total int32
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, status.Error(codes.Internal, "count query failed")
	}

	// Add pagination
	query += " ORDER BY created_at DESC"
	offset := (req.Page - 1) * req.PageSize
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, status.Error(codes.Internal, "query failed")
	}
	defer rows.Close()

	var transactions []*pb.TransactionResponse
	for rows.Next() {
		var txn pb.TransactionResponse
		var completedAt sql.NullString
		var failureReason sql.NullString
		var idempotencyKey sql.NullString
		
		err := rows.Scan(
			&txn.TransactionId, &txn.Reference, &txn.Type, &txn.Status,
			&txn.SourceAccount, &txn.DestinationAccount,
			&txn.Amount, &txn.Fee, &txn.Currency, &txn.Description,
			&txn.CreatedAt, &completedAt, &failureReason, &idempotencyKey,
		)
		if err != nil {
			continue
		}
		if completedAt.Valid {
			txn.CompletedAt = completedAt.String
		}
		if failureReason.Valid {
			txn.FailureReason = failureReason.String
		}
		if idempotencyKey.Valid {
			txn.IdempotencyKey = idempotencyKey.String
		}
		transactions = append(transactions, &txn)
	}

	return &pb.ListTransactionsResponse{
		Transactions: transactions,
		TotalCount:   total,
		Page:         req.Page,
		PageSize:     req.PageSize,
	}, nil
}

func (s *PaymentService) CreateWebhook(ctx context.Context, req *pb.CreateWebhookRequest) (*pb.WebhookResponse, error) {
	query := `
		INSERT INTO webhooks (account_id, url, events, secret)
		VALUES ($1, $2, $3, $4)
		RETURNING id, is_active, created_at`
	
	var id string
	var isActive bool
	var createdAt time.Time
	
	events := ""
	for i, e := range req.Events {
		if i > 0 {
			events += ","
		}
		events += e
	}
	
	err := s.db.QueryRowContext(ctx, query, req.AccountId, req.Url, events, req.Secret).Scan(&id, &isActive, &createdAt)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to create webhook")
	}

	return &pb.WebhookResponse{
		WebhookId: id,
		Status:    map[bool]string{true: "active", false: "inactive"}[isActive],
		CreatedAt: createdAt.Format(time.RFC3339),
	}, nil
}

func (s *PaymentService) ConvertCurrency(ctx context.Context, req *pb.CurrencyConversionRequest) (*pb.CurrencyConversionResponse, error) {
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid amount")
	}

	// Get exchange rate (in production, call external API)
	rate := getExchangeRate(req.FromCurrency, req.ToCurrency)
	converted := amount.Mul(rate)

	return &pb.CurrencyConversionResponse{
		FromCurrency:     req.FromCurrency,
		ToCurrency:       req.ToCurrency,
		OriginalAmount:   req.Amount,
		ConvertedAmount:  converted.String(),
		ExchangeRate:     rate.String(),
		Timestamp:        time.Now().Format(time.RFC3339),
	}, nil
}

// Helper functions
func generateReference() string {
	return fmt.Sprintf("PAY%s", uuid.New().String()[:12])
}

func calculateFee(amount decimal.Decimal, method string) decimal.Decimal {
	switch method {
	case "card":
		return amount.Mul(decimal.NewFromFloat(0.029)).Add(decimal.NewFromFloat(0.30))
	case "bank_transfer":
		return decimal.NewFromFloat(0.25)
	case "wallet":
		return decimal.Zero
	default:
		return amount.Mul(decimal.NewFromFloat(0.01))
	}
}

func getExchangeRate(from, to string) decimal.Decimal {
	// Mock rates for demo
	rates := map[string]float64{
		"CADUSD": 0.74,
		"USDCAD": 1.35,
		"CADEUR": 0.68,
		"EURCAD": 1.47,
		"USDUSD": 1.0,
		"CADCAD": 1.0,
	}
	
	key := from + to
	if rate, ok := rates[key]; ok {
		return decimal.NewFromFloat(rate)
	}
	return decimal.NewFromFloat(1.0)
}

func (s *PaymentService) sendWebhookNotification(txn *models.Transaction, event string) {
	// In production, implement with retry logic
	payload := map[string]interface{}{
		"event":       "payment." + event,
		"timestamp":   time.Now().Format(time.RFC3339),
		"data": map[string]interface{}{
			"transaction_id": txn.ID,
			"reference":    txn.Reference,
			"status":       txn.Status,
			"amount":       txn.Amount.String(),
			"currency":     txn.Currency,
		},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		log.Printf("webhook payload marshal failed: %v", err)
		return
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(txn.WebhookURL.String, "application/json", bytes.NewReader(jsonData))
	if err != nil {
		log.Printf("webhook POST to %s failed: %v", txn.WebhookURL.String, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		log.Printf("webhook POST to %s returned status %d", txn.WebhookURL.String, resp.StatusCode)
	}
}

func (s *PaymentService) publishToQueue(txn *models.Transaction, status string) {
	ch, err := s.ramqp.Channel()
	if err != nil {
		return
	}
	defer ch.Close()

	payload, _ := json.Marshal(map[string]interface{}{
		"transaction_id": txn.ID,
		"status":         status,
		"timestamp":      time.Now().Format(time.RFC3339),
	})

	ch.Publish("", "payment_events", false, false,
		amqp091.Publishing{
			ContentType: "application/json",
			Body:        payload,
		})
}

func (s *PaymentService) startWebhookRetryWorker() {
	// Periodically retry failed webhooks
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		s.retryFailedWebhooks()
	}
}

func (s *PaymentService) retryFailedWebhooks() {
	// Query and retry pending webhooks
	// Implementation omitted for brevity
}

// Database helpers
func (s *PaymentService) insertTransaction(ctx context.Context, txn *models.Transaction) error {
	query := `
		INSERT INTO transactions (reference, type, status, source_account, destination_account,
			amount, fee, currency, description, payment_method, idempotency_key, webhook_url, 
			ip_address, device_info, metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id, created_at`

	return s.db.QueryRowContext(ctx, query,
		txn.Reference, txn.Type, txn.Status, txn.SourceAccount, txn.DestinationAccount,
		txn.Amount, txn.Fee, txn.Currency, txn.Description, txn.PaymentMethod,
		txn.IdempotencyKey, txn.WebhookURL, txn.IPAddress, txn.DeviceInfo, txn.Metadata,
	).Scan(&txn.ID, &txn.CreatedAt)
}

func (s *PaymentService) getTransaction(ctx context.Context, id string) (*models.Transaction, error) {
	query := `SELECT * FROM transactions WHERE id = $1`
	row := s.db.QueryRowContext(ctx, query, id)
	return scanTransaction(row)
}

func (s *PaymentService) getTransactionByIdempotencyKey(ctx context.Context, key string) (*models.Transaction, error) {
	query := `SELECT * FROM transactions WHERE idempotency_key = $1`
	row := s.db.QueryRowContext(ctx, query, key)
	return scanTransaction(row)
}

func (s *PaymentService) updateTransactionStatus(ctx context.Context, id, status, failureReason string) error {
	query := `
		UPDATE transactions 
		SET status = $1, failure_reason = $2, updated_at = NOW(),
		    completed_at = CASE WHEN $1 = 'completed' OR $1 = 'failed' THEN NOW() ELSE completed_at END
		WHERE id = $3`
	_, err := s.db.ExecContext(ctx, query, status, failureReason, id)
	return err
}

func scanTransaction(row *sql.Row) (*models.Transaction, error) {
	var txn models.Transaction
	err := row.Scan(
		&txn.ID, &txn.Reference, &txn.Type, &txn.Status,
		&txn.SourceAccount, &txn.DestinationAccount,
		&txn.Amount, &txn.Fee, &txn.Currency, &txn.Description,
		&txn.PaymentMethod, &txn.Metadata, &txn.IdempotencyKey,
		&txn.WebhookURL, &txn.IPAddress, &txn.DeviceInfo,
		&txn.FailureReason, &txn.CreatedAt, &txn.UpdatedAt, &txn.CompletedAt,
	)
	if err == sql.ErrNoRows {
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	return &txn, nil
}

func (s *PaymentService) transactionToProto(txn *models.Transaction) *pb.PaymentResponse {
	return &pb.PaymentResponse{
		TransactionId: txn.ID,
		Reference:     txn.Reference,
		Status:        txn.Status,
		Amount: &pb.Money{
			Currency: txn.Currency,
			Amount:   txn.Amount.String(),
		},
		Fee: &pb.Money{
			Currency: txn.Currency,
			Amount:   txn.Fee.String(),
		},
		CreatedAt: txn.CreatedAt.Format(time.RFC3339),
		FailureReason: txn.FailureReason,
	}
}

func (s *PaymentService) fullTransactionToProto(txn *models.Transaction) *pb.TransactionResponse {
	resp := &pb.TransactionResponse{
		TransactionId:      txn.ID,
		Reference:          txn.Reference,
		Type:               txn.Type,
		Status:             txn.Status,
		SourceAccount:      txn.SourceAccount,
		DestinationAccount: txn.DestinationAccount,
		Amount:             txn.Amount.String(),
		Fee:                txn.Fee.String(),
		Currency:           txn.Currency,
		Description:        txn.Description,
		CreatedAt:          txn.CreatedAt.Format(time.RFC3339),
		UpdatedAt:          txn.UpdatedAt.Format(time.RFC3339),
		FailureReason:      txn.FailureReason,
		IdempotencyKey:     txn.IdempotencyKey.String,
	}
	if txn.CompletedAt.Valid {
		resp.CompletedAt = txn.CompletedAt.Time.Format(time.RFC3339)
	}
	return resp
}

func (s *PaymentService) refundToProto(txn *models.Transaction) *pb.RefundResponse {
	return &pb.RefundResponse{
		RefundId:  txn.ID,
		Reference: txn.Reference,
		Status:    txn.Status,
		Amount: &pb.Money{
			Currency: txn.Currency,
			Amount:   txn.Amount.String(),
		},
		CreatedAt: txn.CreatedAt.Format(time.RFC3339),
	}
}

// nullString wraps a possibly-empty string for nullable text columns.
func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}
