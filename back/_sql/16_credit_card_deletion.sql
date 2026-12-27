CREATE TABLE
    credit_card_deletion_context (
        user_id INTEGER NOT NULL,
        card_id INTEGER NOT NULL,
        PRIMARY KEY (user_id, card_id)
    );

CREATE TABLE
    credit_card_deletion_transactions (
        user_id INTEGER NOT NULL,
        transaction_id INTEGER NOT NULL,
        PRIMARY KEY (user_id, transaction_id)
    );

CREATE TABLE
    credit_purchase_transaction_history (
        purchase_id INTEGER NOT NULL REFERENCES credit_purchases (id),
        transaction_id INTEGER NOT NULL REFERENCES transactions (id),
        PRIMARY KEY (purchase_id, transaction_id)
    );

CREATE TRIGGER credit_purchase_track_transaction BEFORE
UPDATE OF transaction_id ON credit_purchases WHEN OLD.transaction_id IS NOT NULL
AND OLD.transaction_id IS NOT NEW.transaction_id BEGIN INSERT
OR IGNORE INTO credit_purchase_transaction_history (purchase_id, transaction_id)
VALUES
    (OLD.id, OLD.transaction_id);

END;

DROP TRIGGER credit_card_delete;

CREATE TRIGGER credit_card_delete BEFORE DELETE ON credit_cards WHEN NOT EXISTS (
    SELECT
        1
    FROM
        credit_card_deletion_context d
    WHERE
        d.user_id = OLD.user_id
        AND d.card_id = OLD.id
) BEGIN
SELECT
    RAISE (ABORT, 'cards must be deactivated');

END;

DROP TRIGGER credit_payment_no_delete;

CREATE TRIGGER credit_payment_no_delete BEFORE DELETE ON credit_invoice_payments WHEN NOT EXISTS (
    SELECT
        1
    FROM
        credit_card_deletion_context d
    WHERE
        d.user_id = OLD.user_id
        AND d.card_id = OLD.card_id
) BEGIN
SELECT
    RAISE (ABORT, 'payments are immutable');

END;

DROP TRIGGER credit_refund_no_delete;

CREATE TRIGGER credit_refund_no_delete BEFORE DELETE ON credit_refunds WHEN NOT EXISTS (
    SELECT
        1
    FROM
        credit_card_deletion_context d
    WHERE
        d.user_id = OLD.user_id
        AND d.card_id = OLD.card_id
) BEGIN
SELECT
    RAISE (ABORT, 'refunds are immutable');

END;

DROP TRIGGER credit_ledger_no_delete;

CREATE TRIGGER credit_ledger_no_delete BEFORE DELETE ON transactions WHEN (OLD.financial_role != 'NORMAL')
AND NOT EXISTS (
    SELECT
        1
    FROM
        credit_card_deletion_transactions d
    WHERE
        d.transaction_id = OLD.id
        AND d.user_id = OLD.user_id
) BEGIN
SELECT
    RAISE (ABORT, 'credit ledger entries are immutable');

END;

DROP TRIGGER credit_refund_allocation_no_delete;

CREATE TRIGGER credit_refund_allocation_no_delete BEFORE DELETE ON credit_refund_allocations WHEN NOT EXISTS (
    SELECT
        1
    FROM
        credit_refunds r
        JOIN credit_card_deletion_context d ON d.user_id = r.user_id
        AND d.card_id = r.card_id
    WHERE
        r.id = OLD.refund_id
) BEGIN
SELECT
    RAISE (ABORT, 'refund allocations are immutable');

END;

DROP TRIGGER credit_installment_no_delete;

CREATE TRIGGER credit_installment_no_delete BEFORE DELETE ON credit_installments WHEN (
    OLD.status != 'PENDING'
    OR EXISTS (
        SELECT
            1
        FROM
            credit_invoices
        WHERE
            id = OLD.invoice_id
            AND status != 'OPEN'
    )
)
AND NOT EXISTS (
    SELECT
        1
    FROM
        credit_card_deletion_context d
    WHERE
        d.user_id = OLD.user_id
        AND d.card_id = OLD.card_id
) BEGIN
SELECT
    RAISE (ABORT, 'consolidated installments are immutable');

END;

DROP TRIGGER credit_payment_adjustment_no_delete;

CREATE TRIGGER credit_payment_adjustment_no_delete BEFORE DELETE ON credit_payment_adjustments WHEN NOT EXISTS (
    SELECT
        1
    FROM
        credit_invoice_payments p
        JOIN credit_card_deletion_context d ON d.user_id = p.user_id
        AND d.card_id = p.card_id
    WHERE
        p.id = OLD.payment_id
) BEGIN
SELECT
    RAISE (ABORT, 'payment adjustments are immutable');

END;