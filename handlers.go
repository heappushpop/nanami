package main

import (
	"encoding/json/v2"
	"fmt"
	"github.com/alexedwards/scs/v2"
	"golang.org/x/crypto/bcrypt"
	"html/template"
	"log"
	"net/http"
	"time"
	"uuid"
)

func render(sessionManager *scs.SessionManager, path string, w http.ResponseWriter, r *http.Request, data map[string]any) error {
	patterns := []string{
		"tmpls/base.html.tmpl",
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
		"vlessLink": vlessLink,
	}).ParseFS(tmpls, patterns...)

	if err != nil {
		return err
	}

	data["Messages"] = getMessages(sessionManager, r)
	data["Path"] = r.URL.Path
	data["User"] = sessionManager.Get(r.Context(), "user")

	return tmpl.Execute(w, data)
}

func renderError(err error, w http.ResponseWriter, code int) {
	log.Print(err)
	http.Error(w, http.StatusText(code), code)
}

type server struct {
	clientModel    *clientModel
	configModel    *configModel
	statModel      *statModel
	userModel      *userModel
	sessionManager *scs.SessionManager
}

func (s *server) home() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}

		if r.Method == http.MethodDelete {
			email := r.PostFormValue("email")

			if err := s.clientModel.del(r.Context(), email); err != nil {
				renderError(err, w, http.StatusInternalServerError)
				return
			}

			if err := deleteXrayUser(r.Context(), email); err != nil {
				renderError(err, w, http.StatusInternalServerError)
				return
			}

			if err := initXray(r.Context(), s); err != nil {
				renderError(err, w, http.StatusInternalServerError)
				return
			}

			addMessage(s.sessionManager, r, "Client deleted")
			return
		} else if r.Method == http.MethodPost {
			email := r.PostFormValue("email")

			if len(email) < 1 || len(email) > 16 {
				addMessage(s.sessionManager, r, "Invalid email")
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}

			client := &client{
				Email: email,
				ID:    uuid.New().String(),
			}

			if err := s.clientModel.add(r.Context(), client); err != nil {
				renderError(err, w, http.StatusInternalServerError)
				return
			}

			if err := newXrayUser(r.Context(), client); err != nil {
				renderError(err, w, http.StatusInternalServerError)
				return
			}

			if err := initXray(r.Context(), s); err != nil {
				renderError(err, w, http.StatusInternalServerError)
				return
			}

			addMessage(s.sessionManager, r, "Client created")
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}

		clients, err := s.clientModel.all(r.Context())

		if err != nil {
			renderError(err, w, http.StatusInternalServerError)
			return
		}

		now := time.Now()
		since := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).Unix()

		for i, client := range clients {
			stat, err := s.statModel.all(r.Context(), client.Email, since)

			if err != nil {
				renderError(err, w, http.StatusInternalServerError)
				return
			}

			clients[i].Stat = *stat
		}

		config, err := s.configModel.get(r.Context())

		if err != nil {
			renderError(err, w, http.StatusInternalServerError)
			return
		}

		if err = render(s.sessionManager, "tmpls/home.html.tmpl", w, r, map[string]any{"Clients": clients, "Domain": config.Domain}); err != nil {
			renderError(err, w, http.StatusInternalServerError)
			return
		}
	})
}

func (s *server) config() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			domain := r.PostFormValue("domain")

			if len(domain) < 1 || len(domain) > 64 {
				addMessage(s.sessionManager, r, "Invalid domain")
				http.Redirect(w, r, "/config", http.StatusSeeOther)
				return
			}

			if err := s.configModel.set(r.Context(), &config{Domain: domain}); err != nil {
				renderError(err, w, http.StatusInternalServerError)
				return
			}

			if err := initCaddy(r.Context(), s); err != nil {
				renderError(err, w, http.StatusInternalServerError)
				return
			}

			addMessage(s.sessionManager, r, "Config updated")
			http.Redirect(w, r, "/config", http.StatusSeeOther)
			return
		}

		config, err := s.configModel.get(r.Context())

		if err != nil {
			renderError(err, w, http.StatusInternalServerError)
			return
		}

		if err = render(s.sessionManager, "tmpls/config.html.tmpl", w, r, map[string]any{"Config": config}); err != nil {
			renderError(err, w, http.StatusInternalServerError)
			return
		}
	})
}

func (s *server) login() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			name := r.PostFormValue("name")
			password := r.PostFormValue("password")

			u, err := s.userModel.get(r.Context(), name)

			if err != nil {
				u = &user{
					passwordHash: unusedPasswordHash,
				}
			}

			if err := bcrypt.CompareHashAndPassword(u.passwordHash, []byte(password)); err != nil {
				addMessage(s.sessionManager, r, "Invalid credentials")
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			if err := s.sessionManager.RenewToken(r.Context()); err != nil {
				renderError(err, w, http.StatusInternalServerError)
				return
			}

			s.sessionManager.Put(r.Context(), "user", u.name)
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}

		if err := render(s.sessionManager, "tmpls/login.html.tmpl", w, r, map[string]any{}); err != nil {
			renderError(err, w, http.StatusInternalServerError)
			return
		}
	})
}

func (s *server) logout() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.sessionManager.Remove(r.Context(), "user")

		if err := s.sessionManager.RenewToken(r.Context()); err != nil {
			renderError(err, w, http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	})
}

func (*server) online() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		emails, err := allXrayOnline(r.Context())

		if err != nil {
			renderError(err, w, http.StatusInternalServerError)
			return
		}

		if err := json.MarshalWrite(w, struct {
			Emails []string `json:"emails"`
		}{Emails: emails}); err != nil {
			renderError(err, w, http.StatusInternalServerError)
			return
		}
	})
}
