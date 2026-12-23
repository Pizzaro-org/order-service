package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestReadOrdersMethods(t *testing.T) {
	mux := http.NewServeMux()
	registerOrders(mux, nil)
	for _, path := range []string{"/api/orders", "/api/orders/123456"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, path, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s: status = %d", path, rec.Code)
		}
	}
}

func TestReadOrdersPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TEMP TABLE "Order" (
		"id" TEXT PRIMARY KEY, "customerName" TEXT NOT NULL, "phone" TEXT NOT NULL,
		"address" TEXT NOT NULL, "deliveryTime" TEXT NOT NULL, "paymentMethod" TEXT NOT NULL,
		"items" JSONB NOT NULL, "total" INTEGER NOT NULL, "status" TEXT NOT NULL,
		"createdAt" TIMESTAMP NOT NULL, "updatedAt" TIMESTAMP NOT NULL
	)`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 25; i++ {
		_, err := db.Exec(`INSERT INTO "Order" VALUES ($1, 'Анна', '123', 'Москва', 'soon', 'card',
			'[{"name":"Pizza","count":1,"cost":500}]', 500, 'Принято', '2026-01-01 12:00:00', '2026-01-01 12:00:00')`, fmt.Sprintf("%06d", i))
		if err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	registerOrders(mux, db)
	for _, tt := range []struct {
		path        string
		page, count int
		first       string
	}{
		{"/api/orders", 1, 20, "000025"},
		{"/api/orders?page=2", 2, 5, "000005"},
		{"/api/orders?page=3", 3, 0, ""},
		{"/api/orders?page=-1", 1, 20, "000025"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", tt.path, rec.Code, rec.Body.String())
		}
		var result struct {
			Orders []orderResponse `json:"orders"`
			Meta   struct {
				Total      int `json:"total"`
				Page       int `json:"page"`
				TotalPages int `json:"totalPages"`
				PerPage    int `json:"perPage"`
			} `json:"meta"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Meta.Total != 25 || result.Meta.Page != tt.page || result.Meta.TotalPages != 2 || result.Meta.PerPage != 20 || len(result.Orders) != tt.count {
			t.Fatalf("%s: unexpected metadata or count: %+v", tt.path, result.Meta)
		}
		if tt.count > 0 && result.Orders[0].ID != tt.first {
			t.Fatalf("%s: unexpected order", tt.path)
		}
	}
	for _, tt := range []struct {
		path   string
		status int
	}{
		{"/api/orders/000025", http.StatusOK},
		{"/api/orders/missing", http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if rec.Code != tt.status {
			t.Fatalf("%s: status = %d", tt.path, rec.Code)
		}
		if tt.status == http.StatusOK {
			var order orderResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &order); err != nil {
				t.Fatal(err)
			}
			if order.ID != "000025" || order.Status != "Принято" || !json.Valid(order.Items) || order.CreatedAt != "2026-01-01T12:00:00.000Z" || order.UpdatedAt != order.CreatedAt {
				t.Fatalf("unexpected order: %+v", order)
			}
		}
	}
}
