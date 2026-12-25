package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/service"
)

// PaymentHandler handles HTTP requests for payment operations.
type PaymentHandler struct {
	paymentService *service.PaymentService
}

// NewPaymentHandler creates a new PaymentHandler.
func NewPaymentHandler(paymentService *service.PaymentService) *PaymentHandler {
	return &PaymentHandler{paymentService: paymentService}
}

// RegisterRoutes registers all payment HTTP routes on the given Gin engine.
func (h *PaymentHandler) RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api/v1")
	{
		api.GET("/payments/:id", h.GetPayment)
		api.GET("/payments/order/:order_id", h.GetPaymentByOrderID)

		// Customers pay by creating an order. These two are for support staff.
		admin := api.Group("", requireAdmin)
		admin.POST("/payments/process", h.ProcessPayment)
		admin.POST("/payments/:id/refund", h.RefundPayment)
	}
	r.GET("/health", h.HealthCheck)
}

// ProcessPayment handles POST /api/v1/payments/process.
func (h *PaymentHandler) ProcessPayment(c *gin.Context) {
	var req model.ProcessPaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.paymentService.ProcessPayment(c.Request.Context(), &req)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, resp)
}

// GetPayment handles GET /api/v1/payments/:id.
func (h *PaymentHandler) GetPayment(c *gin.Context) {
	id := c.Param("id")

	h.respondPayment(c)(h.paymentService.GetPayment(c.Request.Context(), id))
}

// GetPaymentByOrderID handles GET /api/v1/payments/order/:order_id.
func (h *PaymentHandler) GetPaymentByOrderID(c *gin.Context) {
	orderID := c.Param("order_id")

	h.respondPayment(c)(h.paymentService.GetPaymentByOrderID(c.Request.Context(), orderID))
}

// RefundPayment handles POST /api/v1/payments/:id/refund.
func (h *PaymentHandler) RefundPayment(c *gin.Context) {
	id := c.Param("id")

	var req model.RefundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	refundResp, err := h.paymentService.RefundPayment(c.Request.Context(), id, &req)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, refundResp)
}

// HealthCheck handles GET /health.
func (h *PaymentHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "healthy",
		"service": "payment-service",
	})
}

// respondPayment answers with the payment if it belongs to the caller. A payment
// of somebody else looks the same as one that does not exist.
func (h *PaymentHandler) respondPayment(c *gin.Context) func(*model.Payment, error) {
	return func(payment *model.Payment, err error) {
		if err == nil && !isAdmin(c) && payment.UserID != c.GetHeader("X-User-ID") {
			err = model.ErrNotFound
		}
		if err != nil {
			respondError(c, err)
			return
		}
		c.JSON(http.StatusOK, payment)
	}
}

// isAdmin reads the role the API gateway took from the verified token. The
// gateway removes any X-User-* header a client sends itself.
func isAdmin(c *gin.Context) bool { return c.GetHeader("X-User-Role") == "admin" }

func requireAdmin(c *gin.Context) {
	if !isAdmin(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "administrator role required"})
	}
}

// respondError maps an error to the matching HTTP status. Internal details go to
// the log, not to the client.
func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, model.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, model.ErrDeclined):
		c.JSON(http.StatusPaymentRequired, gin.H{"error": err.Error()})
	case errors.Is(err, model.ErrRefused):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		log.Printf("%s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
