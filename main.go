package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"flag"
	"github.com/alexedwards/scs/sqlite3store"
	"github.com/alexedwards/scs/v2"
	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
	"log"
	"net/http"
	"time"
)

func init() {
	flag.BoolVar(&create, "new", false, "create a user")
	flag.BoolVar(&delete, "delete", false, "delete a user")
	flag.StringVar(&name, "name", "user", "user name to create or delete")
}

var (
	create             bool
	db                 *sql.DB
	delete             bool
	name               string
	sessionManager     *scs.SessionManager
	unusedPasswordHash []byte
)

//go:embed static
var static embed.FS

//go:embed tmpls
var tmpls embed.FS

func restricted(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := sessionManager.GetString(r.Context(), "user")

		if user == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		h.ServeHTTP(w, r)
	})
}

func main() {
	flag.Parse()

	if err := initDB(); err != nil {
		log.Fatal(err)
	}

	defer db.Close()

	switch {
	case create && delete:
		log.Fatal("either new or delete should be specified, not both")
	case create:
		if err := newUserCommand(name); err != nil {
			log.Fatal(err)
		}

		return
	case delete:
		if err := deleteUser(context.Background(), name); err != nil {
			log.Fatal(err)
		}

		return
	}

	if err := initCaddy(); err != nil {
		log.Fatal(err)
	}

	if err := initXray(); err != nil {
		log.Fatal(err)
	}

	tick := time.Tick(time.Second)

	go func() {
		for t := range tick {
			stats, err := getXrayStats()

			if err != nil {
				continue
			}

			for email, stat := range stats {
				if stat.Down == 0 && stat.Up == 0 {
					continue
				}

				if err := newStat(context.Background(), t.Unix(), email, stat); err != nil {
					log.Print(err)
				}
			}
		}
	}()

	var err error

	unusedPasswordHash, err = bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)

	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()

	mux.Handle("GET /static/", http.FileServerFS(static))

	mux.Handle("GET /", restricted(homeHandler{}))
	mux.Handle("POST /", restricted(homeHandler{}))
	mux.Handle("GET /api/online", restricted(onlineHandler{}))
	mux.Handle("GET /config", restricted(configHandler{}))
	mux.Handle("POST /config", restricted(configHandler{}))
	mux.Handle("GET /login", loginHandler{})
	mux.Handle("POST /login", loginHandler{})
	mux.Handle("POST /logout", restricted(logoutHandler{}))

	sessionManager = scs.New()
	sessionManager.Store = sqlite3store.New(db)

	srv := http.Server{
		Addr:    ":8080",
		Handler: http.NewCrossOriginProtection().Handler(sessionManager.LoadAndSave(mux)),
	}

	srv.Protocols = new(http.Protocols)
	srv.Protocols.SetUnencryptedHTTP2(true)

	log.Fatal(srv.ListenAndServe())
}
