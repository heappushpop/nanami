package main

import (
	"context"
	"database/sql"
)

func initDB(ctx context.Context, dataSourceName string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", dataSourceName)

	if err != nil {
		return nil, err
	}

	if _, err = db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS clients(email TEXT UNIQUE NOT NULL, id TEXT UNIQUE NOT NULL);
CREATE TABLE IF NOT EXISTS config(domain TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sessions(token TEXT PRIMARY KEY, data BLOB NOT NULL, expiry REAL NOT NULL);
CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions(expiry);
CREATE TABLE IF NOT EXISTS stats(created_at INTEGER NOT NULL, down INTEGER NOT NULL, email TEXT NOT NULL, up INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS users(name TEXT UNIQUE NOT NULL, password_hash TEXT NOT NULL);`); err != nil {
		return nil, err
	}

	return db, nil
}

type client struct {
	Email string `json:"email"`
	ID    string `json:"id"`
	Stat  stat   `json:"-"`
}

type clientModel struct {
	db *sql.DB
}

func (m *clientModel) add(ctx context.Context, client *client) error {
	if _, err := m.db.ExecContext(
		ctx,
		"INSERT INTO clients(email, id) VALUES(?, ?)",
		client.Email,
		client.ID,
	); err != nil {
		return err
	}

	return nil
}

func (m *clientModel) all(ctx context.Context) ([]client, error) {
	clients := []client{}

	rows, err := m.db.QueryContext(ctx, "SELECT email, id FROM clients")

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		client := client{}

		if err := rows.Scan(&client.Email, &client.ID); err != nil {
			return nil, err
		}

		clients = append(clients, client)
	}

	return clients, nil
}

func (m *clientModel) del(ctx context.Context, email string) error {
	if _, err := m.db.ExecContext(
		ctx,
		"DELETE FROM clients WHERE email = ?",
		email,
	); err != nil {
		return err
	}

	return nil
}

type config struct {
	Domain string
}

type configModel struct {
	db *sql.DB
}

func (m *configModel) get(ctx context.Context) (*config, error) {
	config := &config{}

	if err := m.db.QueryRowContext(
		ctx,
		"SELECT domain FROM config WHERE rowid = 1",
	).Scan(&config.Domain); err != nil {
		return nil, err
	}

	return config, nil
}

func (m *configModel) set(ctx context.Context, config *config) error {
	if _, err := m.db.ExecContext(
		ctx,
		"INSERT OR REPLACE INTO config(rowid, domain) VALUES(1, ?)",
		config.Domain,
	); err != nil {
		return err
	}

	return nil
}

type stat struct {
	CreatedAt int64
	Down      int64
	Email     string
	Up        int64
}

type statModel struct {
	db *sql.DB
}

func (m *statModel) add(ctx context.Context, stat *stat) error {
	if _, err := m.db.ExecContext(
		ctx,
		"INSERT INTO stats(created_at, down, email, up) VALUES(?, ?, ?, ?)",
		stat.CreatedAt,
		stat.Down,
		stat.Email,
		stat.Up,
	); err != nil {
		return err
	}

	return nil
}

func (m *statModel) all(ctx context.Context, email string, since int64) (*stat, error) {
	stat := &stat{}

	rows, err := m.db.QueryContext(
		ctx,
		"SELECT created_at, down, email, up FROM stats WHERE created_at >= ? AND email = ?",
		since,
		email,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		var down, up int64

		if err := rows.Scan(&stat.CreatedAt, &down, &stat.Email, &up); err != nil {
			return nil, err
		}

		stat.Down += down
		stat.Up += up
	}

	return stat, nil
}

type user struct {
	name         string
	passwordHash []byte
}

type userModel struct {
	db *sql.DB
}

func (m *userModel) add(ctx context.Context, user *user) error {
	if _, err := m.db.ExecContext(
		ctx,
		"INSERT INTO users(name, password_hash) VALUES(?, ?)",
		user.name,
		user.passwordHash,
	); err != nil {
		return err
	}

	return nil
}

func (m *userModel) del(ctx context.Context, name string) error {
	if _, err := m.db.ExecContext(
		ctx,
		"DELETE FROM users WHERE name = ?",
		name,
	); err != nil {
		return err
	}

	return nil
}

func (m *userModel) get(ctx context.Context, name string) (*user, error) {
	user := &user{}

	if err := m.db.QueryRowContext(
		ctx,
		"SELECT name, password_hash FROM users WHERE name = ?",
		name,
	).Scan(&user.name, &user.passwordHash); err != nil {
		return nil, err
	}

	return user, nil
}
