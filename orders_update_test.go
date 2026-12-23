package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestUpdateOrderInvalid(t *testing.T) {
	mux := http.NewServeMux()
	registerOrders(mux, nil)
	for _, body := range []string{"{", "{}", `{"status":"unknown"}`, `{"status":"Принято"} {}`} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/api/orders/123456", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d", body, rec.Code)
		}
	}
}

func TestUpdateOrderPostgres(t *testing.T) {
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
	_, err = db.Exec(`INSERT INTO "Order" VALUES ('123456', 'Анна', '123', 'Москва', 'soon', 'card',
		'[{"name":"Pizza","count":1,"cost":500}]', 500, 'Принято', '2020-01-01', '2020-01-01')`)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerOrders(mux, db)
	for _, status := range []string{"Готовится", "Доставляется", "Доставлено", "Принято"} {
		body, err := json.Marshal(map[string]string{"status": status})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/api/orders/123456", strings.NewReader(string(body))))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
		var order orderResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &order); err != nil {
			t.Fatal(err)
		}
		if order.ID != "123456" || order.Status != status || order.CustomerName != "Анна" || !json.Valid(order.Items) || order.UpdatedAt == "2020-01-01T00:00:00.000Z" {
			t.Fatalf("unexpected order: %+v", order)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/api/orders/missing", strings.NewReader(`{"status":"Принято"}`)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d", rec.Code)
	}
}
