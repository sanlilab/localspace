// Command svc is the service every repository of the acceptance tests' shopping system runs. It listens on $PORT
// and answers:
//
//	GET  /health      200
//	POST /bookings    inserts a row into bookings through $DATABASE_URL
//	GET  /count       the number of rows in bookings
//	GET  /env/<KEY>   the value of env KEY
//	GET  /readonly    "select=<ok|err> insert=<ok|denied>" through $BOOKING_DB_URL
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "ok") })
	mux.HandleFunc("POST /bookings", func(w http.ResponseWriter, r *http.Request) {
		exec(w, r.Context(), os.Getenv("DATABASE_URL"), "INSERT INTO bookings (note) VALUES ('created')")
	})
	mux.HandleFunc("GET /count", func(w http.ResponseWriter, r *http.Request) {
		conn, err := pgx.Connect(r.Context(), os.Getenv("DATABASE_URL"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)

			return
		}

		defer conn.Close(r.Context())

		var n int
		if err = conn.QueryRow(r.Context(), "SELECT count(*) FROM bookings").Scan(&n); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)

			return
		}

		_, _ = fmt.Fprint(w, n)
	})
	mux.HandleFunc("GET /env/{key}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, os.Getenv(r.PathValue("key")))
	})
	mux.HandleFunc("GET /readonly", func(w http.ResponseWriter, r *http.Request) {
		conn, err := pgx.Connect(r.Context(), os.Getenv("BOOKING_DB_URL"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)

			return
		}

		defer conn.Close(r.Context())

		sel, ins := "ok", "ok"

		var n int
		if err = conn.QueryRow(r.Context(), "SELECT count(*) FROM bookings").Scan(&n); err != nil {
			sel = "err"
		}

		if _, err = conn.Exec(r.Context(), "INSERT INTO bookings (note) VALUES ('ro')"); err != nil &&
			strings.Contains(err.Error(), "permission denied") {
			ins = "denied"
		}

		_, _ = fmt.Fprintf(w, "select=%s insert=%s", sel, ins)
	})

	log.Fatal(http.ListenAndServe(":"+os.Getenv("PORT"), mux)) //nolint:gosec // G114: a test fixture.
}

func exec(w http.ResponseWriter, ctx context.Context, dsn, sql string) {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	defer conn.Close(ctx)

	if _, err = conn.Exec(ctx, sql); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	_, _ = fmt.Fprint(w, "ok")
}
