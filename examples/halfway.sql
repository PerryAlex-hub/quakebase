UPDATE wallets SET balance = balance * 100;
ALTER TABLE wallets ALTER COLUMN balance TYPE bigint;
