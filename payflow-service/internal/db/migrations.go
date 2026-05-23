package db

import (
	"database/sql"
	"fmt"
)

func Migrate(db *sql.DB) error {
	migrations := []string{
		`CREATE TABLE IF NOT EXISTS transactions (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			reference VARCHAR(50) UNIQUE NOT NULL,
			type VARCHAR(20) NOT NULL CHECK (type IN ('payment', 'refund')),
			status VARCHAR(20) NOT NULL CHECK (status IN ('pending', 'processing', 'completed', 'failed')),
			source_account VARCHAR(100) NOT NULL,
			destination_account VARCHAR(100) NOT NULL,
			amount DECIMAL(19,4) NOT NULL,
			fee DECIMAL(19,4) DEFAULT 0,
			currency VARCHAR(3) NOT NULL,
			description TEXT,
			payment_method VARCHAR(50),
			metadata JSONB,
			idempotency_key VARCHAR(100) UNIQUE,
			webhook_url VARCHAR(500),
			ip_address INET,
			device_info VARCHAR(255),
			failure_reason TEXT,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			completed_at TIMESTAMP,
			CONSTRAINT positive_amount CHECK (amount > 0)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_reference ON transactions(reference)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_idempotency ON transactions(idempotency_key)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_source ON transactions(source_account, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_destination ON transactions(destination_account, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_status ON transactions(status)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_created ON transactions(created_at DESC)`,
		`CREATE TABLE IF NOT EXISTS webhooks (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			account_id VARCHAR(100) NOT NULL,
			url VARCHAR(500) NOT NULL,
			events VARCHAR(255) NOT NULL, -- comma-separated
			secret VARCHAR(255) NOT NULL,
			is_active BOOLEAN DEFAULT true,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS webhook_deliveries (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			webhook_id UUID NOT NULL REFERENCES webhooks(id),
			event_type VARCHAR(100) NOT NULL,
			payload JSONB NOT NULL,
			response_status INT,
			response_body TEXT,
			delivered_at TIMESTAMP,
			delivery_attempts INT DEFAULT 0,
			next_retry_at TIMESTAMP,
			status VARCHAR(20) NOT NULL DEFAULT 'pending',
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_status ON webhook_deliveries(status, next_retry_at)`,
	}

	for i, migration := range migrations {
		if _, err := db.Exec(migration); err != nil {
			return fmt.Errorf("migration %d failed: %w", i, err)
		}
	}

	return nil
}
