package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/service"
)

// OrderHandler exposes HTTP endpoints for order operations.
type OrderHandler struct {
	orderService *service.OrderService
}

// NewOrderHandler creates a new handler.
func NewOrderHandler(orderService *service.OrderService) *OrderHandler {
	return &OrderHandler{orderService: orderService}
}

// RegisterRoutes attaches the order routes to the provided Gin router group.
func (h *OrderHandler) RegisterRoutes(rg *gin.RouterGroup) {
	orders := rg.Group("/orders", requireUser)
	orders.POST("", h.CreateOrder)
	orders.GET("/:id", h.GetOrder)
	orders.GET("", h.ListOrders)
	orders.PUT("/:id/status", requireAdmin, h.UpdateOrderStatus)
	orders.POST("/:id/cancel", h.CancelOrder)
}

// CreateOrder handles POST /api/v1/orders
func (h *OrderHandler) CreateOrder(c *gin.Context) {
	var req model.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.UserID = c.GetHeader("X-User-ID")
	req.CustomerEmail = c.GetHeader("X-User-Email")

	order, err := h.orderService.CreateOrder(c.Request.Context(), &req)
	if err != nil {
		// With an order: it was created, but the saga failed and undid it.
		respondError(c, err, order)
		return
	}

	c.JSON(http.StatusCreated, order)
}

// GetOrder handles GET /api/v1/orders/:id
func (h *OrderHandler) GetOrder(c *gin.Context) {
	if order, ok := h.ownOrder(c); ok {
		c.JSON(http.StatusOK, order)
	}
}

// ListOrders handles GET /api/v1/orders. Administrators may ask for another
// user's orders with ?user_id=...
func (h *OrderHandler) ListOrders(c *gin.Context) {
	userID := c.GetHeader("X-User-ID")
	if other := c.Query("user_id"); other != "" && isAdmin(c) {
		userID = other
	}

	orders, err := h.orderService.ListOrders(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err, nil)
		return
	}

	c.JSON(http.StatusOK, orders)
}

// UpdateOrderStatus handles PUT /api/v1/orders/:id/status
func (h *OrderHandler) UpdateOrderStatus(c *gin.Context) {
	id := c.Param("id")
	var req model.UpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.orderService.UpdateOrderStatus(c.Request.Context(), id, req.Status); err != nil {
		respondError(c, err, nil)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "status updated"})
}

// CancelOrder handles POST /api/v1/orders/:id/cancel
func (h *OrderHandler) CancelOrder(c *gin.Context) {
	order, ok := h.ownOrder(c)
	if !ok {
		return
	}
	if err := h.orderService.CancelOrder(c.Request.Context(), order.ID); err != nil {
		respondError(c, err, nil)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "order cancelled"})
}

// HealthCheck handles GET /health
func HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "healthy",
		"service": "order-service",
	})
}

// ownOrder loads the order if it belongs to the caller. An order of somebody
// else looks the same as one that does not exist.
func (h *OrderHandler) ownOrder(c *gin.Context) (*model.Order, bool) {
	order, err := h.orderService.GetOrder(c.Request.Context(), c.Param("id"))
	if err == nil && !isAdmin(c) && order.UserID != c.GetHeader("X-User-ID") {
		err = model.ErrNotFound
	}
	if err != nil {
		respondError(c, err, nil)
		return nil, false
	}
	return order, true
}

// The API gateway takes these headers from the verified token and removes any
// X-User-* header a client sends itself.
func requireUser(c *gin.Context) {
	if c.GetHeader("X-User-ID") == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
	}
}

func requireAdmin(c *gin.Context) {
	if !isAdmin(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "administrator role required"})
	}
}

func isAdmin(c *gin.Context) bool { return c.GetHeader("X-User-Role") == "admin" }

// respondError maps an error to the matching HTTP status. Internal details go to
// the log, not to the client.
func respondError(c *gin.Context, err error, order *model.Order) {
	status, message := http.StatusInternalServerError, "internal server error"
	switch {
	case errors.Is(err, model.ErrInvalid):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, model.ErrNotFound):
		status, message = http.StatusNotFound, err.Error()
	case errors.Is(err, model.ErrRejected), errors.Is(err, model.ErrConflict):
		status, message = http.StatusConflict, err.Error()
	case errors.Is(err, model.ErrUnfinished):
		message = model.ErrUnfinished.Error()
		fallthrough
	default:
		log.Printf("%s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	}
	body := gin.H{"error": message}
	if order != nil {
		body["order"] = order
	}
	c.JSON(status, body)
}
