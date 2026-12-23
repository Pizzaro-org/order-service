package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
)

type createOrderRequest struct {
	CustomerName  string            `json:"customerName"`
	Phone         string            `json:"phone"`
	Address       string            `json:"address"`
	DeliveryTime  string            `json:"deliveryTime"`
	PaymentMethod string            `json:"paymentMethod"`
	Items         []json.RawMessage `json:"items"`
	Total         int32             `json:"total"`
}

func (o createOrderRequest) valid() bool {
	for _, raw := range o.Items {
		var item struct {
			Name  string  `json:"name"`
			Count int     `json:"count"`
			Cost  float64 `json:"cost"`
		}
		if json.Unmarshal(raw, &item) != nil || strings.TrimSpace(item.Name) == "" || item.Count <= 0 || item.Cost <= 0 {
			return false
		}
	}
	return strings.TrimSpace(o.CustomerName) != "" &&
		strings.TrimSpace(o.Phone) != "" &&
		strings.TrimSpace(o.Address) != "" &&
		strings.TrimSpace(o.DeliveryTime) != "" &&
		strings.TrimSpace(o.PaymentMethod) != "" &&
		len(o.Items) > 0 && o.Total > 0
}

func registerOrders(mux *http.ServeMux, db *sql.DB) {
	mux.HandleFunc("/api/orders/", func(w http.ResponseWriter, r *http.Request) {
		getOrder(w, r, db)
	})
	mux.HandleFunc("/api/orders", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			listOrders(w, r, db)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, POST")
			writeOrderError(w, http.StatusMethodNotAllowed, "Method Not Allowed")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		decoder := json.NewDecoder(r.Body)
		var order createOrderRequest
		if err := decoder.Decode(&order); err != nil {
			writeOrderError(w, http.StatusBadRequest, "Invalid order")
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF || !order.valid() {
			writeOrderError(w, http.StatusBadRequest, "Invalid order")
			return
		}
		items, err := json.Marshal(order.Items)
		if err != nil {
			writeOrderError(w, http.StatusBadRequest, "Invalid order")
			return
		}
		for attempt := 0; attempt < 5; attempt++ {
			number, err := rand.Int(rand.Reader, big.NewInt(1000000))
			if err != nil {
				writeOrderError(w, http.StatusInternalServerError, "Could not create order")
				return
			}
			id := fmt.Sprintf("%06d", number.Int64())
			var inserted string
			err = db.QueryRowContext(r.Context(), `
				INSERT INTO "Order" ("id", "customerName", "phone", "address", "deliveryTime",
					"paymentMethod", "items", "total", "status", "updatedAt")
				VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, 'Принято', CURRENT_TIMESTAMP)
				ON CONFLICT ("id") DO NOTHING RETURNING "id"`,
				id, order.CustomerName, order.Phone, order.Address, order.DeliveryTime,
				order.PaymentMethod, string(items), order.Total).Scan(&inserted)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				writeOrderError(w, http.StatusInternalServerError, "Could not create order")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"id": inserted})
			return
		}
		writeOrderError(w, http.StatusInternalServerError, "Could not create order")
	})
}

func writeOrderError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
