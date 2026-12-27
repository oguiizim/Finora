CREATE TABLE credit_cards (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    credit_limit INTEGER NOT NULL CHECK (credit_limit > 0),
    closing_day INTEGER NOT NULL CHECK (closing_day BETWEEN 1 AND 31),
    due_day INTEGER NOT NULL CHECK (due_day BETWEEN 1 AND 31),
    is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (id, user_id)
);
CREATE INDEX idx_credit_cards_user ON credit_cards(user_id, is_active);

CREATE TABLE credit_invoices (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    card_id INTEGER NOT NULL,
    closing_date TEXT NOT NULL,
    due_date TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','CLOSED','PAID')),
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now')),
    FOREIGN KEY (card_id, user_id) REFERENCES credit_cards(id, user_id),
    UNIQUE(card_id, closing_date),
    UNIQUE(id, card_id, user_id)
);
CREATE INDEX idx_credit_invoices_user_card ON credit_invoices(user_id, card_id, closing_date);

CREATE TABLE credit_purchases (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    card_id INTEGER NOT NULL,
    description TEXT NOT NULL CHECK (length(trim(description)) > 0),
    total_amount INTEGER NOT NULL CHECK (total_amount > 0),
    installments INTEGER NOT NULL CHECK (installments > 0),
    purchase_date TEXT NOT NULL,
    category_id INTEGER REFERENCES categories(id),
    status TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','CANCELED')),
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now')),
    FOREIGN KEY (card_id, user_id) REFERENCES credit_cards(id, user_id),
    UNIQUE(id, card_id, user_id)
);
CREATE INDEX idx_credit_purchases_user_card ON credit_purchases(user_id, card_id, purchase_date);

CREATE TABLE credit_installments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    purchase_id INTEGER NOT NULL,
    invoice_id INTEGER NOT NULL,
    card_id INTEGER NOT NULL,
    user_id INTEGER NOT NULL,
    installment_number INTEGER NOT NULL CHECK (installment_number > 0),
    amount INTEGER NOT NULL CHECK (amount > 0),
    status TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','PAID','CANCELED')),
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    FOREIGN KEY (purchase_id, card_id, user_id) REFERENCES credit_purchases(id, card_id, user_id),
    FOREIGN KEY (invoice_id, card_id, user_id) REFERENCES credit_invoices(id, card_id, user_id),
    UNIQUE(purchase_id, installment_number)
);
CREATE INDEX idx_credit_installments_invoice ON credit_installments(invoice_id, status);

CREATE TABLE credit_invoice_payments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    card_id INTEGER NOT NULL,
    invoice_id INTEGER NOT NULL,
    transaction_id INTEGER NOT NULL REFERENCES transactions(id),
    amount INTEGER NOT NULL CHECK (amount > 0),
    payment_date TEXT NOT NULL,
    idempotency_key TEXT NOT NULL CHECK (length(trim(idempotency_key)) > 0),
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    FOREIGN KEY (invoice_id, card_id, user_id) REFERENCES credit_invoices(id, card_id, user_id),
    UNIQUE(user_id, idempotency_key),
    UNIQUE(transaction_id)
);
CREATE INDEX idx_credit_payments_invoice ON credit_invoice_payments(invoice_id);

ALTER TABLE recurring_expenses ADD COLUMN card_id INTEGER REFERENCES credit_cards(id);
ALTER TABLE recurring_expense_payments ADD COLUMN credit_purchase_id INTEGER REFERENCES credit_purchases(id);
ALTER TABLE transactions ADD COLUMN financial_role TEXT NOT NULL DEFAULT 'NORMAL' CHECK (financial_role IN ('NORMAL','CREDIT_PURCHASE','INVOICE_PAYMENT'));
