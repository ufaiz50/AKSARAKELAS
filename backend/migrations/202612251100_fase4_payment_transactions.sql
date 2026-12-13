-- Fase 4.3: Pluggable Indonesian Payment Gateway Transactions Ledger (QRIS & Virtual Account)
-- Immutable financial ledger (no soft delete). Idempotent PostgreSQL 16 migration.

CREATE TABLE IF NOT EXISTS payment_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE RESTRICT,
    invoice_id UUID NOT NULL REFERENCES subscription_invoices(id) ON DELETE RESTRICT,
    provider VARCHAR(30) NOT NULL,
    payment_channel VARCHAR(30) NOT NULL,
    external_order_id VARCHAR(120) NOT NULL,
    external_transaction_id VARCHAR(120) NULL,
    webhook_event_id VARCHAR(120) NULL,
    amount_idr BIGINT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    checkout_url TEXT NOT NULL DEFAULT '',
    qr_string TEXT NOT NULL DEFAULT '',
    va_number VARCHAR(64) NOT NULL DEFAULT '',
    va_bank VARCHAR(30) NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    paid_at TIMESTAMPTZ NULL,
    raw_request_json JSONB NULL,
    raw_webhook_json JSONB NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_payment_tx_provider CHECK (provider IN ('mock', 'midtrans', 'xendit', 'tripay')),
    CONSTRAINT chk_payment_tx_channel CHECK (payment_channel IN ('qris', 'va_bca', 'va_bni', 'va_bri', 'va_mandiri', 'va_permata', 'other')),
    CONSTRAINT chk_payment_tx_amount CHECK (amount_idr > 0),
    CONSTRAINT chk_payment_tx_status CHECK (status IN ('pending', 'paid', 'expired', 'failed', 'refunded'))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_payment_tx_external_order
    ON payment_transactions (external_order_id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_payment_tx_provider_event
    ON payment_transactions (provider, webhook_event_id)
    WHERE webhook_event_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_payment_tx_school_invoice
    ON payment_transactions (school_id, invoice_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_payment_tx_status_expires
    ON payment_transactions (status, expires_at)
    WHERE status = 'pending';
