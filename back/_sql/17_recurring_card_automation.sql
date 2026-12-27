CREATE TABLE recurring_card_automation_start (
  recurring_expense_id INTEGER PRIMARY KEY REFERENCES recurring_expenses(id) ON DELETE CASCADE,
  starts_on TEXT NOT NULL
);
INSERT INTO recurring_card_automation_start(recurring_expense_id, starts_on)
SELECT id, date('now','-3 hours') FROM recurring_expenses WHERE card_id IS NOT NULL;
CREATE TRIGGER recurring_card_automation_insert AFTER INSERT ON recurring_expenses
WHEN NEW.card_id IS NOT NULL
BEGIN
  INSERT INTO recurring_card_automation_start(recurring_expense_id,starts_on) VALUES(NEW.id,date('now','-3 hours'));
END;
CREATE TRIGGER recurring_card_automation_update AFTER UPDATE OF card_id ON recurring_expenses
WHEN NEW.card_id IS NOT NULL AND NEW.card_id IS NOT OLD.card_id
BEGIN
  INSERT INTO recurring_card_automation_start(recurring_expense_id,starts_on) VALUES(NEW.id,date('now','-3 hours'))
  ON CONFLICT(recurring_expense_id) DO UPDATE SET starts_on=excluded.starts_on;
END;
