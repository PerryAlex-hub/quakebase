CREATE TABLE users (
  id serial PRIMARY KEY,
  email text NOT NULL UNIQUE,
  country text NOT NULL,
  created_at timestamptz NOT NULL,
  last_login timestamptz
);

INSERT INTO users (email, country, created_at)
SELECT
  'user' || n || '@example.com',
  (ARRAY['Nigeria', 'Ghana', 'Kenya', 'Brazil', 'India'])[1 + n % 5],
  now() - (n % 1000) * interval '1 day'
FROM generate_series(1, 1500000) AS n;

CREATE TABLE wallets (
  user_id int PRIMARY KEY REFERENCES users (id),
  balance int NOT NULL
);

INSERT INTO wallets (user_id, balance)
SELECT n, 1 + n % 5000 FROM generate_series(1, 100000) AS n;

VACUUM ANALYZE users, wallets;
