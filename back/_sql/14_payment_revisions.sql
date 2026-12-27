CREATE TABLE
    credit_payment_adjustments (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        user_id INTEGER NOT NULL REFERENCES users (id),
        payment_id INTEGER NOT NULL REFERENCES credit_invoice_payments (id),
        transaction_id INTEGER NOT NULL REFERENCES transactions (id),
        delta INTEGER NOT NULL CHECK (delta != 0),
        result_amount INTEGER NOT NULL CHECK (result_amount >= 0),
        kind TEXT NOT NULL CHECK (kind IN ('UPDATE', 'DELETE')),
        idempotency_key TEXT NOT NULL,
        created_at TEXT NOT NULL DEFAULT (datetime ('now')),
        UNIQUE (user_id, idempotency_key),
        UNIQUE (transaction_id)
    );

CREATE INDEX idx_credit_payment_adjustments_payment ON credit_payment_adjustments (payment_id);

CREATE VIEW
    credit_effective_payments AS
SELECT
    p.id,
    p.user_id,
    p.card_id,
    p.invoice_id,
    p.transaction_id,
    p.amount + COALESCE(
        (
            SELECT
                SUM(a.delta)
            FROM
                credit_payment_adjustments a
            WHERE
                a.payment_id = p.id
        ),
        0
    ) AS amount,
    p.payment_date,
    p.idempotency_key,
    p.created_at
FROM
    credit_invoice_payments p;

CREATE TABLE
    credit_payment_purchase_locks (
        payment_id INTEGER NOT NULL REFERENCES credit_invoice_payments (id),
        purchase_id INTEGER NOT NULL REFERENCES credit_purchases (id),
        PRIMARY KEY (payment_id, purchase_id)
    );

INSERT
OR IGNORE INTO credit_payment_purchase_locks (payment_id, purchase_id)
SELECT DISTINCT
    p.id,
    purchase.id
FROM
    credit_invoice_payments p
    JOIN credit_installments i ON i.invoice_id = p.invoice_id
    JOIN credit_purchases purchase ON purchase.id = i.purchase_id
WHERE
    purchase.created_at <= p.created_at;

CREATE TRIGGER credit_payment_adjustment_insert BEFORE INSERT ON credit_payment_adjustments WHEN NOT EXISTS (
    SELECT
        1
    FROM
        credit_invoice_payments p
    WHERE
        p.id = NEW.payment_id
        AND p.user_id = NEW.user_id
)
OR NOT EXISTS (
    SELECT
        1
    FROM
        transactions t
    WHERE
        t.id = NEW.transaction_id
        AND t.user_id = NEW.user_id
        AND t.financial_role = 'INVOICE_PAYMENT'
        AND t.amount = abs(NEW.delta)
        AND (
            (
                NEW.delta > 0
                AND t.type = 'EXPENSE'
            )
            OR (
                NEW.delta < 0
                AND t.type = 'INCOME'
            )
        )
) BEGIN
SELECT
    RAISE (ABORT, 'invalid payment adjustment');

END;

CREATE TRIGGER credit_payment_adjustment_no_update BEFORE
UPDATE ON credit_payment_adjustments BEGIN
SELECT
    RAISE (ABORT, 'payment adjustments are immutable');

END;

CREATE TRIGGER credit_payment_adjustment_no_delete BEFORE DELETE ON credit_payment_adjustments BEGIN
SELECT
    RAISE (ABORT, 'payment adjustments are immutable');

END;