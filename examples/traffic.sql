-- name: login
UPDATE users SET last_login = now()
WHERE id = (SELECT 1 + floor(random() * 1500000)::int);

-- name: view profile
SELECT id, email, country FROM users
WHERE id = (SELECT 1 + floor(random() * 1500000)::int);
