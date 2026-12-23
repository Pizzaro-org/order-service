package orders

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const ordersPerPage = 20

type orderResponse struct {
	ID            string          `json:"id"`
	CustomerName  string          `json:"customerName"`
	Phone         string          `json:"phone"`
	Address       string          `json:"address"`
	DeliveryTime  string          `json:"deliveryTime"`
	PaymentMethod string          `json:"paymentMethod"`
	Items         json.RawMessage `json:"items"`
	Total         int32           `json:"total"`
	Status        string          `json:"status"`
	CreatedAt     string          `json:"createdAt"`
	UpdatedAt     string          `json:"updatedAt"`
}

const orderColumns = `"id", "customerName", "phone", "address", "deliveryTime", "paymentMethod",
	"items", "total", "status", "createdAt", "updatedAt"`

func scanOrder(row interface{ Scan(...any) error }) (orderResponse, error) {
	var order orderResponse
	var items []byte
	var created, updated time.Time
	err := row.Scan(&order.ID, &order.CustomerName, &order.Phone, &order.Address,
		&order.DeliveryTime, &order.PaymentMethod, &items, &order.Total, &order.Status, &created, &updated)
	if err != nil {
		return order, err
	}
	order.Items = json.RawMessage(items)
	const timestamp = "2006-01-02T15:04:05.000Z"
	order.CreatedAt = created.UTC().Format(timestamp)
	order.UpdatedAt = updated.UTC().Format(timestamp)
	return order, nil
}

func listOrders(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 || page-1 > math.MaxInt/ordersPerPage {
		page = 1
	}
	var total int
	if err := db.QueryRowContext(r.Context(), `SELECT count(*) FROM "Order"`).Scan(&total); err != nil {
		writeOrderError(w, http.StatusInternalServerError, "Could not fetch orders")
		return
	}
	rows, err := db.QueryContext(r.Context(), `SELECT `+orderColumns+` FROM "Order"
		ORDER BY "createdAt" DESC, "id" DESC LIMIT $1 OFFSET $2`, ordersPerPage, (page-1)*ordersPerPage)
	if err != nil {
		writeOrderError(w, http.StatusInternalServerError, "Could not fetch orders")
		return
	}
	defer rows.Close()
	orders := make([]orderResponse, 0)
	for rows.Next() {
		order, err := scanOrder(rows)
		if err != nil {
			writeOrderError(w, http.StatusInternalServerError, "Could not fetch orders")
			return
		}
		orders = append(orders, order)
	}
	if rows.Err() != nil {
		writeOrderError(w, http.StatusInternalServerError, "Could not fetch orders")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"orders": orders,
		"meta":   map[string]int{"total": total, "page": page, "totalPages": (total + ordersPerPage - 1) / ordersPerPage, "perPage": ordersPerPage},
	})
}

func getOrder(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	id := strings.TrimPrefix(r.URL.Path, "/api/orders/")
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPatch {
		updateOrderStatus(w, r, db, id)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET, PATCH")
		writeOrderError(w, http.StatusMethodNotAllowed, "Method Not Allowed")
		return
	}
	order, err := scanOrder(db.QueryRowContext(r.Context(), `SELECT `+orderColumns+` FROM "Order" WHERE "id" = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		writeOrderError(w, http.StatusNotFound, "Заказ не найден")
		return
	}
	if err != nil {
		writeOrderError(w, http.StatusInternalServerError, "Could not fetch order")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(order)
}
