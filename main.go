package main

import (
	"context"
	"crypto/rand"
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

var (
	unusedPasswordHash []byte
)

//go:embed static
var static embed.FS

//go:embed tmpls
var tmpls embed.FS

func main() {
	create := flag.Bool("new", false, "create a user")
	delete := flag.Bool("delete", false, "delete a user")
	name := flag.String("name", "user", "user name to create or delete")
	flag.Parse()

	ctx := context.Background()

	db, err := initDB(ctx, "/var/lib/nanami/data.db")

	if err != nil {
		log.Fatal(err)
	}

	defer db.Close()

	password := make([]byte, 32)
	rand.Read(password)
	unusedPasswordHash, err = bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)

	if err != nil {
		log.Fatal(err)
	}

	sessionManager := scs.New()
	sessionManager.Store = sqlite3store.New(db)

	s := &server{
		clientModel:    &clientModel{db: db},
		configModel:    &configModel{db: db},
		statModel:      &statModel{db: db},
		sessionManager: sessionManager,
	}

	switch {
	case *create && *delete:
		log.Fatal("either new or delete should be specified, not both")
	case *create:
		if err := newUserCommand(ctx, s, *name); err != nil {
			log.Fatal(err)
		}

		return
	case *delete:
		if err := s.userModel.del(ctx, *name); err != nil {
			log.Fatal(err)
		}

		return
	}

	if err := initCaddy(ctx, s); err != nil {
		log.Fatal(err)
	}

	if err := initXray(ctx, s); err != nil {
		log.Fatal(err)
	}

	tick := time.Tick(time.Second)

	go func() {
		for t := range tick {
			stats, err := allXrayStats(ctx)

			if err != nil {
				continue
			}

			for email, v := range stats {
				if v.Down == 0 && v.Up == 0 {
					continue
				}

				if err := s.statModel.add(ctx, &stat{
					CreatedAt: t.Unix(),
					Down:      v.Down,
					Email:     email,
					Up:        v.Up,
				}); err != nil {
					log.Print(err)
				}
			}
		}
	}()

	mux := http.NewServeMux()

	mux.Handle("DELETE /", s.restricted(s.home()))
	mux.Handle("GET /", s.restricted(s.home()))
	mux.Handle("POST /", s.restricted(s.home()))
	mux.Handle("GET /config", s.restricted(s.config()))
	mux.Handle("POST /config", s.restricted(s.config()))
	mux.Handle("GET /login", s.login())
	mux.Handle("POST /login", s.login())
	mux.Handle("POST /logout", s.restricted(s.logout()))
	mux.Handle("GET /online", s.restricted(s.online()))
	mux.Handle("GET /static/", http.FileServerFS(static))

	srv := http.Server{
		Addr:    ":8080",
		Handler: security(http.NewCrossOriginProtection().Handler(sessionManager.LoadAndSave(mux))),
	}

	srv.Protocols = new(http.Protocols)
	srv.Protocols.SetUnencryptedHTTP2(true)

	log.Fatal(srv.ListenAndServe())
}
