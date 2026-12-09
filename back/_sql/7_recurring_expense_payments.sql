CREATE TABLE recurring_expense_payments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    recurring_expense_id INTEGER NOT NULL REFERENCES recurring_expenses(id) ON DELETE CASCADE,
    transaction_id INTEGER REFERENCES transactions(id) ON DELETE SET NULL,
    occurrence_date TEXT NOT NULL,
    paid_at TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE(recurring_expense_id, occurrence_date)
);
