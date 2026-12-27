CREATE TABLE credit_refunds (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    card_id INTEGER NOT NULL,
    purchase_id INTEGER NOT NULL,
    transaction_id INTEGER REFERENCES transactions(id),
    refunded_amount INTEGER NOT NULL CHECK (refunded_amount >= 0),
    refund_date TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    FOREIGN KEY (purchase_id, card_id, user_id) REFERENCES credit_purchases(id, card_id, user_id),
    UNIQUE (purchase_id),
    UNIQUE (user_id, idempotency_key)
);
CREATE TABLE credit_refund_allocations (
    refund_id INTEGER NOT NULL REFERENCES credit_refunds(id),
    invoice_id INTEGER NOT NULL REFERENCES credit_invoices(id),
    amount INTEGER NOT NULL CHECK (amount > 0),
    PRIMARY KEY (refund_id, invoice_id)
);
CREATE INDEX idx_credit_refund_invoice ON credit_refund_allocations(invoice_id);
