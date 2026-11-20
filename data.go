package main

import (
	"context"
	"database/sql"
	_ "github.com/mattn/go-sqlite3"
)

func initData(dataSourceName string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", dataSourceName)

	if err != nil {
		return nil, err
	}

	const sql = `
CREATE TABLE IF NOT EXISTS clients(email TEXT UNIQUE NOT NULL, id TEXT UNIQUE NOT NULL);
CREATE TABLE IF NOT EXISTS sessions(token TEXT PRIMARY KEY, data BLOB NOT NULL, expiry REAL NOT NULL);
CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions(expiry);
CREATE TABLE IF NOT EXISTS stats(created_at INTEGER NOT NULL, down INTEGER NOT NULL, email TEXT NOT NULL, up INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS users(name TEXT UNIQUE NOT NULL, password_hash TEXT NOT NULL);
`

	if _, err = db.ExecContext(context.Background(), sql); err != nil {
		return nil, err
	}

	return db, nil
}

type data struct {
	db *sql.DB
}

type client struct {
	Down  int64  `json:"-"`
	Email string `json:"email"`
	ID    string `json:"id"`
	Up    int64  `json:"-"`
}

func (data *data) addClient(ctx context.Context, client *client) error {
	if _, err := data.db.ExecContext(ctx, "INSERT INTO clients(email, id) VALUES(?, ?)", client.Email, client.ID); err != nil {
		return err
	}

	return nil
}

func (data *data) allClients(ctx context.Context) ([]*client, error) {
	clients := []*client{}

	rows, err := data.db.QueryContext(ctx, "SELECT email, id FROM clients")

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		client := &client{}

		if err := rows.Scan(&client.Email, &client.ID); err != nil {
			return nil, err
		}

		clients = append(clients, client)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return clients, nil
}

func (data *data) delClient(ctx context.Context, email string) error {
	if _, err := data.db.ExecContext(ctx, "DELETE FROM clients WHERE email = ?", email); err != nil {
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

func (data *data) addStat(ctx context.Context, stat *stat) error {
	if _, err := data.db.ExecContext(ctx, "INSERT INTO stats(created_at, down, email, up) VALUES(?, ?, ?, ?)", stat.CreatedAt, stat.Down, stat.Email, stat.Up); err != nil {
		return err
	}

	return nil
}

func (data *data) allStats(ctx context.Context, email string) ([]*stat, error) {
	stats := []*stat{}

	rows, err := data.db.QueryContext(ctx, "SELECT created_at, down, email, up FROM stats WHERE email = ?", email)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		stat := &stat{}

		if err := rows.Scan(&stat.CreatedAt, &stat.Down, &stat.Email, &stat.Up); err != nil {
			return nil, err
		}

		stats = append(stats, stat)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return stats, nil
}

type user struct {
	name         string
	passwordHash []byte
}

func (data *data) addUser(ctx context.Context, user *user) error {
	if _, err := data.db.ExecContext(ctx, "INSERT INTO users(name, password_hash) VALUES(?, ?)", user.name, user.passwordHash); err != nil {
		return err
	}

	return nil
}

func (data *data) getUser(ctx context.Context, name string) (*user, error) {
	user := &user{}

	if err := data.db.QueryRowContext(ctx, "SELECT name, password_hash FROM users WHERE name = ?", name).Scan(&user.name, &user.passwordHash); err != nil {
		return nil, err
	}

	return user, nil
}
