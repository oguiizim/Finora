ALTER TABLE recurring_expenses ADD COLUMN paid_installments INTEGER NOT NULL DEFAULT 0 CHECK (paid_installments >= 0);
UPDATE recurring_expenses
SET paid_installments = MIN(installments, (SELECT COUNT(*) FROM recurring_expense_payments WHERE recurring_expense_id = recurring_expenses.id))
WHERE installments IS NOT NULL;
