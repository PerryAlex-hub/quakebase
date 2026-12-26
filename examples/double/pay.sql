-- stop if: no rows
SELECT 1 FROM orders WHERE id = 1 AND status = 'unpaid';

UPDATE wallets SET balance = balance - 30 WHERE user_id = 1;

INSERT INTO payments (order_id, amount) VALUES (1, 30);

UPDATE orders SET status = 'paid' WHERE id = 1;
