BEGIN;

-- stop if: no rows
UPDATE orders SET status = 'paid' WHERE id = 1 AND status = 'unpaid';

UPDATE wallets SET balance = balance - 30 WHERE user_id = 1;

INSERT INTO payments (order_id, amount) VALUES (1, 30);

COMMIT;
