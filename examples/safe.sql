DROP INDEX CONCURRENTLY IF EXISTS users_country_created_at;
CREATE INDEX CONCURRENTLY users_country_created_at ON users (country, created_at);
