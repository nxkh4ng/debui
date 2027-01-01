-- +goose Up
-- Created out of alphabetical order to test ORDER BY name.
CREATE TABLE products (
    id INTEGER PRIMARY KEY,
    sku TEXT NOT NULL UNIQUE
);

-- AUTOINCREMENT creates internal table sqlite_sequence.
CREATE TABLE users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL
);

-- WITHOUT ROWID table is still type = 'table'.
CREATE TABLE settings (
    key TEXT PRIMARY KEY,
    value TEXT
) WITHOUT ROWID;

CREATE VIEW active_users AS
SELECT id, name FROM users;

CREATE INDEX idx_users_name ON users(name);

-- +goose StatementBegin
CREATE TRIGGER trg_users_name_not_empty
AFTER INSERT ON users
WHEN NEW.name = ''
BEGIN
    SELECT RAISE(ABORT, 'name must not be empty');
END;
-- +goose StatementEnd

INSERT INTO products (id, sku) VALUES
    (1, 'SKU-001'),
    (2, 'SKU-002');

INSERT INTO users (id, name) VALUES
    (1, 'Alice'),
    (2, 'Bob');

INSERT INTO settings (key, value) VALUES
    ('theme', 'dark'),
    ('language', NULL);

-- +goose Down
DROP VIEW IF EXISTS active_users;
DROP TABLE IF EXISTS settings;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS products;
