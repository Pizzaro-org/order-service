package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Pizzaro-org/order-service/internal/orders"
	"github.com/Pizzaro-org/order-service/internal/server"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatal("could not configure database")
	}
	defer db.Close()
	token := os.Getenv("SERVICE_TOKEN")
	if token == "" {
		log.Fatal("SERVICE_TOKEN is required")
	}
	api := http.NewServeMux()
	orders.Register(api, db)
	srv := &http.Server{
		Addr:              ":8080",
		Handler:           server.New(db, api, token),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Fatal(srv.ListenAndServe())
}
