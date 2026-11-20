package main

import (
	"encoding/json/v2"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"html/template"
	"log"
	"net/http"
	"time"
	"uuid"
)

var funcMap = template.FuncMap{
	"scale":     scale,
	"shorten":   shorten,
	"vlessLink": vlessLink,
}

func render(path string, w http.ResponseWriter, r *http.Request, data map[string]any) error {
	patterns := []string{
		"tmpls/base.html.tmpl",
		path,
	}

	tmpl, err := template.New("base.html.tmpl").Funcs(funcMap).ParseFS(tmpls, patterns...)

	if err != nil {
		return err
	}

	data["Flashes"] = getFlashes(r)
	data["Path"] = r.URL.Path
	data["User"] = sessionManager.Get(r.Context(), "user")

	return tmpl.Execute(w, data)
}

func renderError(w http.ResponseWriter, code int) {
	http.Error(w, http.StatusText(code), code)
}

func scale(n int64) string {
	i := 0
	units := []string{"b", "KiB", "MiB", "GiB", "TiB"}

	for n/1024 > 0 {
		n /= 1024
		i++
	}

	return fmt.Sprintf("%d%s", n, units[i])
}

func shorten(s string, max int) string {
	if len(s) <= max {
		return s
	}

	return s[:max-3] + "..."
}

type homeHandler struct{}

func (homeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	if r.Method == http.MethodPost {
		action := r.PostFormValue("action")

		switch {
		case action == "new":
			email := r.PostFormValue("email")

			if len(email) < 1 || len(email) > 16 {
				addFlash(r, "Invalid email")
				http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
				return
			}

			client := &client{
				Email: email,
				ID:    uuid.New().String(),
			}

			if err := newClient(r.Context(), client); err != nil {
				log.Print(err)
				renderError(w, http.StatusInternalServerError)
				return
			}

			if err := newXrayUser(client); err != nil {
				log.Print(err)
				renderError(w, http.StatusInternalServerError)
				return
			}

			if err := initXray(); err != nil {
				log.Print(err)
				renderError(w, http.StatusInternalServerError)
				return
			}

			addFlash(r, "Client created")
			http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
			return
		case action == "delete":
			email := r.PostFormValue("email")

			if err := deleteClient(r.Context(), email); err != nil {
				log.Print(err)
				renderError(w, http.StatusInternalServerError)
				return
			}

			if err := deleteXrayUser(email); err != nil {
				log.Print(err)
				renderError(w, http.StatusInternalServerError)
				return
			}

			if err := initXray(); err != nil {
				log.Print(err)
				renderError(w, http.StatusInternalServerError)
				return
			}

			addFlash(r, "Client deleted")
			http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
			return
		default:
			log.Print("invalid action")
			renderError(w, http.StatusUnprocessableEntity)
			return
		}
	}

	clients, err := getClients(r.Context())

	if err != nil {
		log.Print(err)
		renderError(w, http.StatusInternalServerError)
		return
	}

	now := time.Now()
	since := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)

	for _, client := range clients {
		stat, err := getStats(r.Context(), client.Email, since.Unix())

		if err != nil {
			log.Print(err)
			renderError(w, http.StatusInternalServerError)
			return
		}

		client.Stat = stat
	}

	if err = render("tmpls/home.html.tmpl", w, r, map[string]any{"Clients": clients}); err != nil {
		log.Print(err)
		renderError(w, http.StatusInternalServerError)
		return
	}
}

type configHandler struct{}

func (configHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		domain := r.PostFormValue("domain")

		if len(domain) < 1 || len(domain) > 64 {
			addFlash(r, "Invalid domain")
			http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
			return
		}

		config := &config{
			Domain: domain,
		}

		if err := saveConfig(r.Context(), config); err != nil {
			log.Print(err)
			renderError(w, http.StatusInternalServerError)
			return
		}

		if err := initCaddy(); err != nil {
			log.Print(err)
			renderError(w, http.StatusInternalServerError)
			return
		}

		addFlash(r, "Config updated")
		http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
		return
	}

	config, err := getConfig(r.Context())

	if err != nil {
		log.Print(err)
		renderError(w, http.StatusInternalServerError)
		return
	}

	if err = render("tmpls/config.html.tmpl", w, r, map[string]any{"Config": config}); err != nil {
		log.Print(err)
		renderError(w, http.StatusInternalServerError)
		return
	}
}

type loginHandler struct{}

func (loginHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		name := r.PostFormValue("name")
		password := r.PostFormValue("password")

		u, err := getUser(r.Context(), name)

		if err != nil {
			u = &user{
				passwordHash: unusedPasswordHash,
			}
		}

		if err := bcrypt.CompareHashAndPassword(u.passwordHash, []byte(password)); err != nil {
			addFlash(r, "Invalid credentials")
			http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
			return
		}

		if err := sessionManager.RenewToken(r.Context()); err != nil {
			log.Print(err)
			renderError(w, http.StatusInternalServerError)
			return
		}

		sessionManager.Put(r.Context(), "user", u.name)
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	if err := render("tmpls/login.html.tmpl", w, r, map[string]any{}); err != nil {
		log.Print(err)
		renderError(w, http.StatusInternalServerError)
		return
	}
}

type logoutHandler struct{}

func (logoutHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	sessionManager.Remove(r.Context(), "user")

	if err := sessionManager.RenewToken(r.Context()); err != nil {
		log.Print(err)
		renderError(w, http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
	return
}

type onlineHandler struct{}

func (onlineHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	emails, err := getXrayOnline()

	if err != nil {
		log.Print(err)
		renderError(w, http.StatusInternalServerError)
		return
	}

	if err := json.MarshalWrite(w, struct {
		Emails []string `json:"emails"`
	}{Emails: emails}); err != nil {
		log.Print(err)
		renderError(w, http.StatusInternalServerError)
		return
	}
}

type registerHandler struct{}

func (registerHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		name := r.PostFormValue("name")
		password := r.PostFormValue("password")
		errors := false

		if len(name) < 1 || len(name) > 16 || len(password) < 16 || len(password) > 72 {
			errors = true
			password = unusedPassword
		}

		passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)

		if errors || err != nil {
			addFlash(r, "Invalid credentials")
			http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
			return
		}

		user := &user{
			name:         name,
			passwordHash: passwordHash,
		}

		if err := newUser(r.Context(), user); err != nil {
			log.Print(err)
			renderError(w, http.StatusInternalServerError)
			return
		}

		addFlash(r, "User created")
		sessionManager.Put(r.Context(), "user", user.name)
		http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
		return
	}

	if err := render("tmpls/register.html.tmpl", w, r, map[string]any{}); err != nil {
		log.Print(err)
		renderError(w, http.StatusInternalServerError)
		return
	}
}
