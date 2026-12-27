CREATE TABLE credit_payment_noop_keys (
 user_id INTEGER NOT NULL REFERENCES users(id),
 payment_id INTEGER NOT NULL REFERENCES credit_invoice_payments(id) ON DELETE CASCADE,
 result_amount INTEGER NOT NULL CHECK(result_amount > 0),
 idempotency_key TEXT NOT NULL,
 PRIMARY KEY(user_id,idempotency_key)
);
CREATE TABLE recurring_card_billing_errors (
 recurring_expense_id INTEGER NOT NULL REFERENCES recurring_expenses(id) ON DELETE CASCADE,
 occurrence_date TEXT NOT NULL,
 message TEXT NOT NULL,
 updated_at TEXT NOT NULL DEFAULT (datetime('now')),
 PRIMARY KEY(recurring_expense_id,occurrence_date)
);
