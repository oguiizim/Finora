ALTER TABLE categories ADD COLUMN system_key TEXT;
CREATE UNIQUE INDEX idx_categories_system_key ON categories(user_id, system_key) WHERE system_key IS NOT NULL;
ALTER TABLE credit_purchases ADD COLUMN transaction_id INTEGER REFERENCES transactions(id);
CREATE UNIQUE INDEX idx_credit_purchase_transaction ON credit_purchases(transaction_id) WHERE transaction_id IS NOT NULL;
