CREATE TRIGGER credit_recurring_insert BEFORE INSERT ON recurring_expenses
WHEN NEW.card_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM credit_cards c WHERE c.id=NEW.card_id AND c.user_id=NEW.user_id AND c.is_active=1)
BEGIN SELECT RAISE(ABORT, 'invalid recurring card owner'); END;
CREATE TRIGGER credit_recurring_update BEFORE UPDATE OF card_id,user_id ON recurring_expenses
WHEN NEW.card_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM credit_cards c WHERE c.id=NEW.card_id AND c.user_id=NEW.user_id AND c.is_active=1)
BEGIN SELECT RAISE(ABORT, 'invalid recurring card owner'); END;
CREATE TRIGGER credit_card_owner_update BEFORE UPDATE OF user_id ON credit_cards
WHEN NEW.user_id != OLD.user_id
BEGIN SELECT RAISE(ABORT, 'card owner cannot change'); END;
CREATE TRIGGER credit_card_delete BEFORE DELETE ON credit_cards
BEGIN SELECT RAISE(ABORT, 'cards must be deactivated'); END;
CREATE TRIGGER credit_card_deactivate BEFORE UPDATE OF is_active ON credit_cards
WHEN NEW.is_active=0 AND OLD.is_active=1 AND (EXISTS (SELECT 1 FROM credit_installments WHERE card_id=OLD.id AND status='PENDING') OR EXISTS (SELECT 1 FROM recurring_expenses WHERE card_id=OLD.id AND status='ACTIVE'))
BEGIN SELECT RAISE(ABORT, 'card has obligations'); END;
CREATE TRIGGER credit_purchase_insert BEFORE INSERT ON credit_purchases
WHEN NOT EXISTS (SELECT 1 FROM credit_cards WHERE id=NEW.card_id AND user_id=NEW.user_id AND is_active=1)
 OR (NEW.category_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM categories WHERE id=NEW.category_id AND user_id=NEW.user_id))
 OR (NEW.transaction_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM transactions WHERE id=NEW.transaction_id AND user_id=NEW.user_id AND financial_role='CREDIT_PURCHASE'))
BEGIN SELECT RAISE(ABORT, 'invalid purchase ownership'); END;
CREATE TRIGGER credit_purchase_update BEFORE UPDATE OF card_id,user_id,category_id,transaction_id ON credit_purchases
WHEN NOT EXISTS (SELECT 1 FROM credit_cards WHERE id=NEW.card_id AND user_id=NEW.user_id)
 OR (NEW.category_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM categories WHERE id=NEW.category_id AND user_id=NEW.user_id))
 OR (NEW.transaction_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM transactions WHERE id=NEW.transaction_id AND user_id=NEW.user_id AND financial_role='CREDIT_PURCHASE'))
BEGIN SELECT RAISE(ABORT, 'invalid purchase ownership'); END;
CREATE TRIGGER credit_invoice_insert BEFORE INSERT ON credit_invoices
WHEN NOT EXISTS (SELECT 1 FROM credit_cards WHERE id=NEW.card_id AND user_id=NEW.user_id)
BEGIN SELECT RAISE(ABORT, 'invalid invoice ownership'); END;
CREATE TRIGGER credit_invoice_update BEFORE UPDATE OF card_id,user_id ON credit_invoices
WHEN NOT EXISTS (SELECT 1 FROM credit_cards WHERE id=NEW.card_id AND user_id=NEW.user_id)
BEGIN SELECT RAISE(ABORT, 'invalid invoice ownership'); END;
CREATE TRIGGER credit_installment_insert BEFORE INSERT ON credit_installments
WHEN NOT EXISTS (SELECT 1 FROM credit_purchases WHERE id=NEW.purchase_id AND card_id=NEW.card_id AND user_id=NEW.user_id)
 OR NOT EXISTS (SELECT 1 FROM credit_invoices WHERE id=NEW.invoice_id AND card_id=NEW.card_id AND user_id=NEW.user_id AND status='OPEN')
BEGIN SELECT RAISE(ABORT, 'invalid installment ownership or invoice status'); END;
CREATE TRIGGER credit_installment_update BEFORE UPDATE OF purchase_id,invoice_id,card_id,user_id ON credit_installments
WHEN NOT EXISTS (SELECT 1 FROM credit_purchases WHERE id=NEW.purchase_id AND card_id=NEW.card_id AND user_id=NEW.user_id)
 OR NOT EXISTS (SELECT 1 FROM credit_invoices WHERE id=NEW.invoice_id AND card_id=NEW.card_id AND user_id=NEW.user_id)
BEGIN SELECT RAISE(ABORT, 'invalid installment ownership'); END;
CREATE TRIGGER credit_payment_insert BEFORE INSERT ON credit_invoice_payments
WHEN NOT EXISTS (SELECT 1 FROM credit_invoices WHERE id=NEW.invoice_id AND card_id=NEW.card_id AND user_id=NEW.user_id)
 OR NOT EXISTS (SELECT 1 FROM transactions WHERE id=NEW.transaction_id AND user_id=NEW.user_id AND financial_role='INVOICE_PAYMENT' AND amount=NEW.amount)
BEGIN SELECT RAISE(ABORT, 'invalid payment ownership'); END;
CREATE TRIGGER credit_refund_insert BEFORE INSERT ON credit_refunds
WHEN NOT EXISTS (SELECT 1 FROM credit_purchases WHERE id=NEW.purchase_id AND card_id=NEW.card_id AND user_id=NEW.user_id)
 OR (NEW.transaction_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM transactions WHERE id=NEW.transaction_id AND user_id=NEW.user_id AND financial_role='CREDIT_PURCHASE' AND type='INCOME' AND amount=NEW.refunded_amount))
BEGIN SELECT RAISE(ABORT, 'invalid refund ownership'); END;
CREATE TRIGGER credit_occurrence_insert BEFORE INSERT ON recurring_expense_payments
WHEN NEW.credit_purchase_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM recurring_expenses e JOIN credit_purchases p ON p.id=NEW.credit_purchase_id AND p.user_id=e.user_id AND p.card_id=e.card_id WHERE e.id=NEW.recurring_expense_id)
BEGIN SELECT RAISE(ABORT, 'invalid recurring purchase ownership'); END;
CREATE TRIGGER credit_payment_no_update BEFORE UPDATE ON credit_invoice_payments
BEGIN SELECT RAISE(ABORT, 'payments are immutable'); END;
CREATE TRIGGER credit_payment_no_delete BEFORE DELETE ON credit_invoice_payments
BEGIN SELECT RAISE(ABORT, 'payments are immutable'); END;
CREATE TRIGGER credit_refund_no_update BEFORE UPDATE ON credit_refunds
BEGIN SELECT RAISE(ABORT, 'refunds are immutable'); END;
CREATE TRIGGER credit_refund_no_delete BEFORE DELETE ON credit_refunds
BEGIN SELECT RAISE(ABORT, 'refunds are immutable'); END;
CREATE TRIGGER credit_ledger_no_delete BEFORE DELETE ON transactions
WHEN OLD.financial_role != 'NORMAL'
BEGIN SELECT RAISE(ABORT, 'credit ledger entries are immutable'); END;
CREATE TRIGGER credit_ledger_no_rewrite BEFORE UPDATE OF user_id,financial_role,type,amount,category_id,date ON transactions
WHEN OLD.financial_role != 'NORMAL'
BEGIN SELECT RAISE(ABORT, 'credit ledger entries are immutable'); END;
CREATE TRIGGER credit_refund_allocation_no_update BEFORE UPDATE ON credit_refund_allocations
BEGIN SELECT RAISE(ABORT, 'refund allocations are immutable'); END;
CREATE TRIGGER credit_refund_allocation_no_delete BEFORE DELETE ON credit_refund_allocations
BEGIN SELECT RAISE(ABORT, 'refund allocations are immutable'); END;
CREATE TRIGGER credit_installment_no_delete BEFORE DELETE ON credit_installments
WHEN OLD.status != 'PENDING' OR EXISTS (SELECT 1 FROM credit_invoices WHERE id=OLD.invoice_id AND status!='OPEN')
BEGIN SELECT RAISE(ABORT, 'consolidated installments are immutable'); END;
CREATE TRIGGER credit_installment_no_rewrite BEFORE UPDATE OF amount,invoice_id,installment_number,purchase_id,card_id,user_id ON credit_installments
WHEN OLD.status != 'PENDING' OR EXISTS (SELECT 1 FROM credit_invoices WHERE id=OLD.invoice_id AND status!='OPEN')
BEGIN SELECT RAISE(ABORT, 'consolidated installments are immutable'); END;
CREATE TRIGGER credit_purchase_no_delete BEFORE DELETE ON credit_purchases
WHEN EXISTS (SELECT 1 FROM credit_installments WHERE purchase_id=OLD.id)
 OR EXISTS (SELECT 1 FROM recurring_expense_payments WHERE credit_purchase_id=OLD.id)
 OR EXISTS (SELECT 1 FROM credit_refunds WHERE purchase_id=OLD.id)
BEGIN SELECT RAISE(ABORT, 'purchases with history are immutable'); END;
