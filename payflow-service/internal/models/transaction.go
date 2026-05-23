package models

import (
	"database/sql"
	"time"

	"github.com/shopspring/decimal"
)

type Transaction struct {
	ID                 string
	Reference          string
	Type               string
	Status             string
	SourceAccount      string
	DestinationAccount string
	Amount             decimal.Decimal
	Fee                decimal.Decimal
	Currency           string
	Description        string
	PaymentMethod      string
	Metadata           string
	IdempotencyKey     sql.NullString
	WebhookURL         sql.NullString
	IPAddress          sql.NullString
	DeviceInfo         sql.NullString
	FailureReason      string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	CompletedAt        sql.NullTime
}
