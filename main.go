package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"text/template"
)

//go:embed static
var static embed.FS

//go:embed tmpls
var tmpls embed.FS

func initCaddy(app *app) error {
	tmpl, err := template.ParseFS(tmpls, "tmpls/Caddyfile.tmpl")

	if err != nil {
		return err
	}

	var b bytes.Buffer

	if err := tmpl.Execute(&b, app.domain); err != nil {
		return err
	}

	resp, err := http.Post("http://127.0.0.1:2019/load", "text/caddyfile", &b)

	if err != nil {
		return err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return errors.New("caddy load failed")
	}

	return nil
}

func replaceMethod(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.PostFormValue("_method") == http.MethodDelete {
			r.Method = http.MethodDelete
		}

		h.ServeHTTP(w, r)
	})
}

func generateNonce() string {
	nonce := make([]byte, 32)
	rand.Read(nonce)

	return base64.StdEncoding.EncodeToString(nonce)
}

func security(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nonce := generateNonce()
		ctx := context.WithValue(r.Context(), nonceKey{}, nonce)

		w.Header().Set("Content-Security-Policy", fmt.Sprintf("base-uri 'none'; default-src 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'; script-src 'nonce-%s'", nonce))
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Strict-Transport-Security", "includeSubDomains; max-age=31536000")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")

		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func main() {
	domain := flag.String("domain", "127.0.0.1", "domain name")

	flag.Parse()

	db, err := initData("/var/lib/nanami/data.db")

	if err != nil {
		slog.Error(fmt.Sprint(err))
		os.Exit(1)
	}

	defer db.Close()

	app, err := newApp(db, *domain)

	if err != nil {
		slog.Error(fmt.Sprint(err))
		os.Exit(1)
	}

	if err := initCaddy(app); err != nil {
		slog.Error(fmt.Sprint(err))
		os.Exit(1)
	}

	if err := initXray(app); err != nil {
		slog.Error(fmt.Sprint(err))
		os.Exit(1)
	}

	mux := http.NewServeMux()

	mux.Handle("DELETE /", app.restricted(app.home()))
	mux.Handle("GET /", app.restricted(app.home()))
	mux.Handle("POST /", app.restricted(app.home()))
	mux.Handle("GET /login", app.login())
	mux.Handle("POST /login", app.limit(app.login()))
	mux.Handle("POST /logout", app.restricted(app.logout()))
	mux.Handle("GET /online", app.restricted(app.online()))
	mux.Handle("GET /register", app.restricted(app.register()))
	mux.Handle("POST /register", app.restricted(app.register()))
	mux.Handle("GET /static/", http.FileServerFS(static))

	srv := http.Server{
		Addr: ":8080",
		Handler: http.NewCrossOriginProtection().Handler(
			replaceMethod(
				security(
					app.sessionManager.LoadAndSave(mux),
				),
			),
		),
		Protocols: new(http.Protocols),
	}

	srv.Protocols.SetUnencryptedHTTP2(true)

	err = srv.ListenAndServe()

	slog.Error(fmt.Sprint(err))
	os.Exit(1)
}
