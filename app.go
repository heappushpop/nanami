package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"github.com/alexedwards/scs/sqlite3store"
	"github.com/alexedwards/scs/v2"
	"golang.org/x/crypto/bcrypt"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"time"
	"uuid"
)

type app struct {
	data               *data
	domain             string
	limiter            *limiter
	randomPasswordHash []byte
	sessionManager     *scs.SessionManager
	xray               *xray
}

func newApp(db *sql.DB, domain string) (*app, error) {
	randomPassword := make([]byte, 32)

	rand.Read(randomPassword)

	randomPasswordHash, err := bcrypt.GenerateFromPassword(randomPassword, bcrypt.DefaultCost)

	if err != nil {
		return nil, err
	}

	sessionManager := scs.New()
	sessionManager.Cookie.Name = "__Host-session"
	sessionManager.Cookie.Secure = true
	sessionManager.HashTokenInStore = true
	sessionManager.Lifetime = 7 * 24 * time.Hour
	sessionManager.Store = sqlite3store.New(db)

	xray, err := newXray()

	if err != nil {
		return nil, err
	}

	app := &app{
		data:               &data{db: db},
		domain:             domain,
		limiter:            newLimiter(),
		randomPasswordHash: randomPasswordHash,
		sessionManager:     sessionManager,
		xray:               xray,
	}

	go app.getStats()

	return app, nil
}

func (app *app) addMessage(r *http.Request, message string) {
	messages := app.getMessages(r)

	app.sessionManager.Put(r.Context(), "messages", append(messages, message))
}

func (app *app) getMessages(r *http.Request) []string {
	messages, ok := app.sessionManager.Pop(r.Context(), "messages").([]string)

	if !ok {
		return nil
	}

	return messages
}

func (app *app) getStats() {
	tick := time.Tick(15 * time.Minute)

	for t := range tick {
		stats, err := app.xray.allStats(context.Background())

		if err != nil {
			slog.Error(fmt.Sprint(err))
			continue
		}

		for email, v := range stats {
			if v.Down == 0 && v.Up == 0 {
				continue
			}

			if err := app.data.addStat(context.Background(), &stat{
				CreatedAt: t.Unix(),
				Down:      v.Down,
				Email:     email,
				Up:        v.Up,
			}); err != nil {
				slog.Error(fmt.Sprint(err))
			}
		}
	}
}

func (app *app) home() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}

		if r.Method == http.MethodDelete {
			email := r.PostFormValue("email")

			if err := app.data.delClient(r.Context(), email); err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			if err := app.xray.delClient(r.Context(), email); err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			if err := initXray(app); err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			app.addMessage(r, "Client deleted")
			return
		} else if r.Method == http.MethodPost {
			email := r.PostFormValue("email")

			if len(email) < 1 || len(email) > 16 {
				app.addMessage(r, "Invalid email")
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}

			client := &client{
				Email: email,
				ID:    uuid.New().String(),
			}

			if err := app.data.addClient(r.Context(), client); err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			if err := app.xray.addClient(r.Context(), client); err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			if err := initXray(app); err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			app.addMessage(r, "Client created")
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}

		clients, err := app.data.allClients(r.Context())

		if err != nil {
			slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}

		for i, client := range clients {
			stats, err := app.data.allStats(r.Context(), client.Email)

			if err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			for _, stat := range stats {
				clients[i].Down += stat.Down
				clients[i].Up += stat.Up
			}
		}

		if err = app.render(filepath.Join("tmpls", "home.html.tmpl"), w, r, map[string]any{"Clients": clients}); err != nil {
			slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}
	})
}

func (app *app) limit(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		visitor := app.limiter.get(r.Header.Get("X-Forwarded-For"))

		if !visitor.limiter.Allow() {
			slog.Error("request limit exceeded", "method", r.Method, "path", r.URL.Path)
			http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
			return
		}

		h.ServeHTTP(w, r)
	})
}

func (app *app) login() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			name := r.PostFormValue("name")
			password := r.PostFormValue("password")

			user, err := app.data.getUser(r.Context(), name)

			var passwordHash []byte

			if err == nil {
				passwordHash = user.passwordHash
			} else {
				passwordHash = app.randomPasswordHash
			}

			if err := bcrypt.CompareHashAndPassword(passwordHash, []byte(password)); err != nil {
				app.addMessage(r, "Invalid credentials")
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			if err := app.sessionManager.RenewToken(r.Context()); err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			app.sessionManager.Put(r.Context(), "user", user.name)
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}

		if err := app.render(filepath.Join("tmpls", "login.html.tmpl"), w, r, map[string]any{}); err != nil {
			slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}
	})
}

func (app *app) logout() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app.sessionManager.Destroy(r.Context())
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
}

func (app *app) online() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		emails, err := app.xray.allClients(r.Context())

		if err != nil {
			slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}

		if err := json.MarshalWrite(w, struct {
			Emails []string `json:"emails"`
		}{Emails: emails}); err != nil {
			slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}
	})
}

func (app *app) register() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			name := r.PostFormValue("name")
			password := r.PostFormValue("password")

			if len(name) < 1 || len(name) > 16 {
				app.addMessage(r, "Invalid name, should be between 1 and 16 characters")
				http.Redirect(w, r, "/register", http.StatusSeeOther)
				return
			}

			if len(password) < 16 || len(password) > 72 {
				app.addMessage(r, "Invalid password, should be between 16 and 72 characters")
				http.Redirect(w, r, "/register", http.StatusSeeOther)
				return
			}

			passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)

			if err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			user := &user{
				name:         name,
				passwordHash: passwordHash,
			}

			if err := app.data.addUser(r.Context(), user); err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			if err := app.sessionManager.RenewToken(r.Context()); err != nil {
				slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			app.sessionManager.Put(r.Context(), "user", user.name)
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}

		if err := app.render(filepath.Join("tmpls", "register.html.tmpl"), w, r, map[string]any{}); err != nil {
			slog.Error(fmt.Sprint(err), "method", r.Method, "path", r.URL.Path)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}
	})
}

type nonceKey struct{}

func (app *app) render(path string, w http.ResponseWriter, r *http.Request, data map[string]any) error {
	patterns := []string{
		filepath.Join("tmpls", "base.html.tmpl"),
		path,
	}

	tmpl, err := template.New("base.html.tmpl").Funcs(template.FuncMap{
		"scale": func(n int64) string {
			i := 0
			units := []string{"b", "KiB", "MiB", "GiB", "TiB"}

			for i < len(units)-1 && n/1024 > 0 {
				n /= 1024
				i++
			}

			return fmt.Sprintf("%d%s", n, units[i])
		},
		"vless": app.vless,
	}).ParseFS(tmpls, patterns...)

	if err != nil {
		return err
	}

	nonce, ok := r.Context().Value(nonceKey{}).(string)

	if !ok {
		errors.New("nonce not found in context")
	}

	data["Messages"] = app.getMessages(r)
	data["Nonce"] = nonce
	data["Path"] = r.URL.Path
	data["User"] = app.sessionManager.Get(r.Context(), "user")

	return tmpl.Execute(w, data)
}

func (app *app) restricted(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !app.sessionManager.Exists(r.Context(), "user") {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		h.ServeHTTP(w, r)
	})
}

func (app *app) vless(id string) (string, error) {
	v := url.Values{
		"alpn":       {"h3"},
		"encryption": {"none"},
		"path":       {"/vless"},
		"security":   {"tls"},
		"sni":        {app.domain},
		"type":       {"xhttp"},
	}

	u := &url.URL{
		Scheme:   "vless",
		User:     url.User(id),
		Host:     fmt.Sprintf("%s:443", app.domain),
		Fragment: app.domain,
		RawQuery: v.Encode(),
	}

	return u.String(), nil
}
