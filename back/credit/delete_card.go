package credit

// DeleteCard permanently removes the card and its related financial records.
// All operations, including the narrowly scoped trigger exceptions, commit together.
func (s *Service) DeleteCard(user, card int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE credit_cards SET id=id WHERE id=? AND user_id=?`, card, user)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCardNotFound
	}
	if _, err = tx.Exec(`INSERT INTO credit_card_deletion_context(user_id,card_id) VALUES(?,?)`, user, card); err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT OR IGNORE INTO credit_card_deletion_transactions(user_id,transaction_id)
 SELECT ?,transaction_id FROM credit_purchases WHERE user_id=? AND card_id=? AND transaction_id IS NOT NULL
 UNION SELECT ?,transaction_id FROM credit_invoice_payments WHERE user_id=? AND card_id=?
 UNION SELECT ?,transaction_id FROM credit_refunds WHERE user_id=? AND card_id=? AND transaction_id IS NOT NULL
 UNION SELECT ?,a.transaction_id FROM credit_payment_adjustments a JOIN credit_invoice_payments p ON p.id=a.payment_id WHERE p.user_id=? AND p.card_id=?
 UNION SELECT ?,h.transaction_id FROM credit_purchase_transaction_history h JOIN credit_purchases p ON p.id=h.purchase_id WHERE p.user_id=? AND p.card_id=?
 UNION SELECT ?,p.transaction_id FROM recurring_expense_payments p JOIN recurring_expenses e ON e.id=p.recurring_expense_id WHERE e.user_id=? AND e.card_id=? AND p.transaction_id IS NOT NULL`, user, user, card, user, user, card, user, user, card, user, user, card, user, user, card, user, user, card)
	if err != nil {
		return err
	}
	queries := []string{
		`DELETE FROM credit_payment_purchase_locks WHERE payment_id IN (SELECT id FROM credit_invoice_payments WHERE user_id=? AND card_id=?) OR purchase_id IN (SELECT id FROM credit_purchases WHERE user_id=? AND card_id=?)`,
		`DELETE FROM credit_payment_adjustments WHERE payment_id IN (SELECT id FROM credit_invoice_payments WHERE user_id=? AND card_id=?)`,
		`DELETE FROM credit_refund_allocations WHERE refund_id IN (SELECT id FROM credit_refunds WHERE user_id=? AND card_id=?)`,
		`DELETE FROM credit_refunds WHERE user_id=? AND card_id=?`,
		`DELETE FROM recurring_expense_payments WHERE recurring_expense_id IN (SELECT id FROM recurring_expenses WHERE user_id=? AND card_id=?) OR credit_purchase_id IN (SELECT id FROM credit_purchases WHERE user_id=? AND card_id=?)`,
		`DELETE FROM recurring_expenses WHERE user_id=? AND card_id=?`,
		`DELETE FROM credit_installments WHERE user_id=? AND card_id=?`,
		`DELETE FROM credit_invoice_payments WHERE user_id=? AND card_id=?`,
		`DELETE FROM credit_purchase_transaction_history WHERE purchase_id IN (SELECT id FROM credit_purchases WHERE user_id=? AND card_id=?)`,
		`DELETE FROM credit_purchases WHERE user_id=? AND card_id=?`,
		`DELETE FROM credit_invoices WHERE user_id=? AND card_id=?`,
		`DELETE FROM transactions WHERE user_id=? AND id IN (SELECT transaction_id FROM credit_card_deletion_transactions WHERE user_id=? AND ? IS NOT NULL)`,
		`DELETE FROM credit_card_deletion_transactions WHERE user_id=? AND ? IS NOT NULL`,
		`DELETE FROM credit_cards WHERE user_id=? AND id=?`,
		`DELETE FROM credit_card_deletion_context WHERE user_id=? AND card_id=?`,
	}
	for i, q := range queries {
		args := []any{user, card}
		if i == 0 || i == 4 {
			args = append(args, user, card)
		}
		if i == 11 {
			args = []any{user, user, card}
		}
		if _, err = tx.Exec(q, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
