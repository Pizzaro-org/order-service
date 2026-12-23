package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

const validOrder = `{"customerName":"Анна","phone":"+79991234567","address":"Москва","deliveryTime":"Как можно скорее","paymentMethod":"card","items":[{"name":"Pizza","count":1,"cost":500}],"total":500}`

func TestCreateOrderInvalid(t *testing.T) {
	mux := http.NewServeMux()
	registerOrders(mux, nil)
	for _, tt := range []struct {
		name   string
		method string
		body   string
		status int
	}{
		{"method", http.MethodGet, "", http.StatusMethodNotAllowed},
		{"malformed", http.MethodPost, "{", http.StatusBadRequest},
		{"empty", http.MethodPost, "{}", http.StatusBadRequest},
		{"trailing", http.MethodPost, validOrder + " {}", http.StatusBadRequest},
		{"total", http.MethodPost, strings.Replace(validOrder, `"total":500`, `"total":0`, 1), http.StatusBadRequest},
		{"items", http.MethodPost, strings.Replace(validOrder, `[{"name":"Pizza","count":1,"cost":500}]`, `[]`, 1), http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(tt.method, "/api/orders", strings.NewReader(tt.body)))
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d", rec.Code, tt.status)
			}
		})
	}
}

func TestCreateOrderPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Keep the temporary table on the same connection throughout the test.
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TEMP TABLE "Order" (
		"id" TEXT PRIMARY KEY, "customerName" TEXT NOT NULL, "phone" TEXT NOT NULL,
		"address" TEXT NOT NULL, "deliveryTime" TEXT NOT NULL, "paymentMethod" TEXT NOT NULL,
		"items" JSONB NOT NULL, "total" INTEGER NOT NULL, "status" TEXT NOT NULL,
		"updatedAt" TIMESTAMP NOT NULL
	)`)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerOrders(mux, db)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(validOrder)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9]{6}$`).MatchString(response.ID) {
		t.Fatalf("invalid id %q", response.ID)
	}
	var status, name, items string
	var total int
	err = db.QueryRow(`SELECT "status", "customerName", "items"::text, "total" FROM "Order" WHERE "id" = $1`, response.ID).Scan(&status, &name, &items, &total)
	if err != nil {
		t.Fatal(err)
	}
	if status != "Принято" || name != "Анна" || total != 500 || !json.Valid([]byte(items)) {
		t.Fatalf("unexpected stored order: %s %s %s %d", status, name, items, total)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(validOrder)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("closed database status = %d", rec.Code)
	}
}
