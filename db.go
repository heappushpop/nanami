package main

import (
	"context"
	"database/sql"
)

func initDB() error {
	var err error

	if db, err = sql.Open("sqlite3", "/var/lib/nanami/db"); err != nil {
		return err
	}

	s := `
CREATE TABLE IF NOT EXISTS clients(email TEXT UNIQUE NOT NULL, id TEXT UNIQUE NOT NULL);
CREATE TABLE IF NOT EXISTS config(domain TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sessions(token TEXT PRIMARY KEY, data BLOB NOT NULL, expiry REAL NOT NULL);
CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions(expiry);
CREATE TABLE IF NOT EXISTS stats(created_at INTEGER NOT NULL, down INTEGER NOT NULL, email TEXT NOT NULL, up INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS users(name TEXT UNIQUE NOT NULL, password_hash TEXT NOT NULL);
`

	if _, err := db.Exec(s); err != nil {
		return err
	}

	_, err = getConfig(context.Background())

	switch {
	case err == sql.ErrNoRows:
		if err := saveConfig(context.Background(), &config{Domain: "127.0.0.1"}); err != nil {
			return err
		}
	case err != nil:
		return err
	}

	return nil
}

type client struct {
	Email string `json:"email"`
	ID    string `json:"id"`
	Stat  *stat  `json:"-"`
}

func getClients(ctx context.Context) ([]*client, error) {
	clients := []*client{}

	rows, err := db.QueryContext(ctx, "SELECT email, id FROM clients")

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

	return clients, nil
}

func newClient(ctx context.Context, client *client) error {
	if _, err := db.ExecContext(ctx, "INSERT INTO clients(email, id) VALUES(?, ?)", client.Email, client.ID); err != nil {
		return err
	}

	return nil
}

func deleteClient(ctx context.Context, email string) error {
	if _, err := db.ExecContext(ctx, "DELETE FROM clients WHERE email = ?", email); err != nil {
		return err
	}

	return nil
}

type config struct {
	Domain string
}

func getConfig(ctx context.Context) (*config, error) {
	config := &config{}

	if err := db.QueryRowContext(ctx, "SELECT domain FROM config WHERE rowid = 1").Scan(&config.Domain); err != nil {
		return nil, err
	}

	return config, nil
}

func saveConfig(ctx context.Context, config *config) error {
	if _, err := db.ExecContext(ctx, "INSERT OR REPLACE INTO config(rowid, domain) VALUES(1, ?)", config.Domain); err != nil {
		return err
	}

	return nil
}

type stat struct {
	Down int64
	Up   int64
}

func getStats(ctx context.Context, email string, t int64) (*stat, error) {
	stat := &stat{}

	rows, err := db.QueryContext(ctx, "SELECT down, up FROM stats WHERE created_at >= ? AND email = ?", t, email)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		var down, up int64

		if err := rows.Scan(&down, &up); err != nil {
			return nil, err
		}

		stat.Down += down
		stat.Up += up
	}

	return stat, nil
}

func newStat(ctx context.Context, createdAt int64, email string, stat *stat) error {
	if _, err := db.ExecContext(ctx, "INSERT INTO stats(created_at, down, email, up) VALUES(?, ?, ?, ?)", createdAt, stat.Down, email, stat.Up); err != nil {
		return err
	}

	return nil
}

type user struct {
	name         string
	passwordHash []byte
}

func getUser(ctx context.Context, name string) (*user, error) {
	user := &user{}

	if err := db.QueryRowContext(ctx, "SELECT name, password_hash FROM users WHERE name = ?", name).Scan(&user.name, &user.passwordHash); err != nil {
		return nil, err
	}

	return user, nil
}

func newUser(ctx context.Context, user *user) error {
	if _, err := db.ExecContext(ctx, "INSERT INTO users(name, password_hash) VALUES(?, ?)", user.name, user.passwordHash); err != nil {
		return err
	}

	return nil
}

func deleteUser(ctx context.Context, name string) error {
	if _, err := db.ExecContext(ctx, "DELETE FROM users WHERE name = ?", name); err != nil {
		return err
	}

	return nil
}
