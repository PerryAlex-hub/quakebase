CREATE TABLE orders (
  id int PRIMARY KEY,
  price int NOT NULL,
  status text NOT NULL DEFAULT 'unpaid'
);

CREATE TABLE wallets (
  user_id int PRIMARY KEY,
  balance int NOT NULL
);

CREATE TABLE payments (
  id serial PRIMARY KEY,
  order_id int NOT NULL REFERENCES orders (id),
  amount int NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO orders (id, price) VALUES (1, 30), (2, 45);
INSERT INTO wallets (user_id, balance) VALUES (1, 100), (2, 100);
