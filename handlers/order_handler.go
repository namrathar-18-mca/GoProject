package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"task-scheduler/models"
	"task-scheduler/scheduler"

	"github.com/gorilla/mux"
)

// OrderHandler exposes customer-facing endpoints for ecommerce requests.
type OrderHandler struct {
	sched *scheduler.Scheduler
}

// NewOrderHandler creates a new OrderHandler.
func NewOrderHandler(s *scheduler.Scheduler) *OrderHandler {
	return &OrderHandler{sched: s}
}

type createOrderRequest struct {
	CustomerName  string          `json:"customer_name"`
	CustomerEmail string          `json:"customer_email"`
	ProductName   string          `json:"product_name"`
	Quantity      int             `json:"quantity"`
	Priority      models.Priority `json:"priority"`
	MaxRetries    int             `json:"max_retries"`
}

// CreateOrder handles POST /api/orders.
func (h *OrderHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var req createOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	req.CustomerName = strings.TrimSpace(req.CustomerName)
	req.CustomerEmail = strings.TrimSpace(strings.ToLower(req.CustomerEmail))
	req.ProductName = strings.TrimSpace(req.ProductName)

	if req.CustomerName == "" {
		respondError(w, http.StatusBadRequest, "customer_name is required")
		return
	}
	if req.CustomerEmail == "" || !strings.Contains(req.CustomerEmail, "@") {
		respondError(w, http.StatusBadRequest, "valid customer_email is required")
		return
	}
	if req.ProductName == "" {
		respondError(w, http.StatusBadRequest, "product_name is required")
		return
	}
	if req.Quantity <= 0 || req.Quantity > 20 {
		req.Quantity = 1
	}
	if req.Priority < models.Low || req.Priority > models.Critical {
		req.Priority = models.Medium
	}
	if req.MaxRetries < 0 {
		req.MaxRetries = 0
	}
	if req.MaxRetries > 5 {
		req.MaxRetries = 5
	}

	duration := req.Quantity*2 + 2
	if duration > 30 {
		duration = 30
	}

	task := &models.Task{
		Name:          fmt.Sprintf("Order %s x%d", req.ProductName, req.Quantity),
		Description:   fmt.Sprintf("%s requested fulfillment", req.CustomerName),
		CustomerName:  req.CustomerName,
		CustomerEmail: req.CustomerEmail,
		ProductName:   req.ProductName,
		Quantity:      req.Quantity,
		Priority:      req.Priority,
		Duration:      duration,
		MaxRetries:    req.MaxRetries,
		Tags:          []string{"order", "ecommerce"},
	}

	h.sched.Submit(task)
	respondJSON(w, http.StatusCreated, task)
}

// GetOrdersByCustomer handles GET /api/orders?email=...
func (h *OrderHandler) GetOrdersByCustomer(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("email")))
	if email == "" {
		respondError(w, http.StatusBadRequest, "email query parameter is required")
		return
	}

	all := h.sched.GetAllTasks()
	orders := make([]*models.Task, 0)
	for _, t := range all {
		if strings.EqualFold(t.CustomerEmail, email) {
			orders = append(orders, t)
		}
	}

	sort.Slice(orders, func(i, j int) bool {
		return orders[i].CreatedAt.After(orders[j].CreatedAt)
	})

	respondJSON(w, http.StatusOK, orders)
}

// GetOrder handles GET /api/orders/{id}.
func (h *OrderHandler) GetOrder(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	t, ok := h.sched.GetTask(id)
	if !ok {
		respondError(w, http.StatusNotFound, "order not found")
		return
	}
	respondJSON(w, http.StatusOK, t)
}
