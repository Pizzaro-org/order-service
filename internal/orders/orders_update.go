package orders

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func updateOrderStatus(w http.ResponseWriter, r *http.Request, db *sql.DB, id string) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body struct {
		Status string `json:"status"`
	}
	decoder := json.NewDecoder(r.Body)
	if decoder.Decode(&body) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeOrderError(w, http.StatusBadRequest, "Invalid status")
		return
	}
	switch body.Status {
	case "Принято", "Готовится", "Доставляется", "Доставлено":
	default:
		writeOrderError(w, http.StatusBadRequest, "Invalid status")
		return
	}
	order, err := scanOrder(db.QueryRowContext(r.Context(), `
		UPDATE "Order" SET "status" = $1, "updatedAt" = CURRENT_TIMESTAMP
		WHERE "id" = $2 RETURNING `+orderColumns, body.Status, id))
	if errors.Is(err, sql.ErrNoRows) {
		writeOrderError(w, http.StatusNotFound, "Заказ не найден")
		return
	}
	if err != nil {
		writeOrderError(w, http.StatusInternalServerError, "Could not update order")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(order)
}
