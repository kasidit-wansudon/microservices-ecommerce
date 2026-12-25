// Package client calls the product and payment services over gRPC.
package client

import (
	"context"
	"fmt"
	"math"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/pb/paymentpb"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/pb/productpb"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/saga"
)

const (
	catalogueTimeout = 5 * time.Second
	paymentTimeout   = 20 * time.Second // Stripe may ask the bank
)

// ProductClient implements saga.ProductServiceClient.
type ProductClient struct {
	api productpb.ProductServiceClient
}

// NewProductClient creates a client on the given connection.
func NewProductClient(conn grpc.ClientConnInterface) *ProductClient {
	return &ProductClient{api: productpb.NewProductServiceClient(conn)}
}

// Quote looks up name and price of the requested products.
func (c *ProductClient) Quote(ctx context.Context, items []model.CreateOrderItem) ([]model.OrderItem, error) {
	ctx, cancel := context.WithTimeout(ctx, catalogueTimeout)
	defer cancel()

	quoted := make([]model.OrderItem, 0, len(items))
	for _, it := range items {
		resp, err := c.api.GetProduct(ctx, &productpb.GetProductRequest{Id: it.ProductID})
		if err != nil {
			return nil, fmt.Errorf("look up product %s: %w", it.ProductID, translate(err))
		}
		p := resp.GetProduct()
		if !p.GetActive() {
			return nil, fmt.Errorf("%w: product %s is not for sale", model.ErrRejected, it.ProductID)
		}
		quoted = append(quoted, model.OrderItem{
			ProductID:   p.GetId(),
			ProductName: p.GetName(),
			Quantity:    it.Quantity,
			UnitPrice:   p.GetPrice(),
		})
	}
	return quoted, nil
}

// ValidateInventory checks whether all items are in stock.
func (c *ProductClient) ValidateInventory(ctx context.Context, items []model.OrderItem) error {
	ctx, cancel := context.WithTimeout(ctx, catalogueTimeout)
	defer cancel()

	for _, it := range items {
		resp, err := c.api.CheckInventory(ctx, &productpb.CheckInventoryRequest{ProductId: it.ProductID, Quantity: int32(it.Quantity)})
		if err != nil {
			return translate(err)
		}
		if !resp.GetAvailable() {
			return fmt.Errorf("%w: only %d of %q in stock", model.ErrRejected, resp.GetCurrentStock(), it.ProductName)
		}
	}
	return nil
}

// ReserveInventory takes the items out of stock.
func (c *ProductClient) ReserveInventory(ctx context.Context, orderID string, items []model.OrderItem) error {
	ctx, cancel := context.WithTimeout(ctx, catalogueTimeout)
	defer cancel()

	req := &productpb.ReserveInventoryRequest{OrderId: orderID}
	for _, it := range items {
		req.Items = append(req.Items, &productpb.InventoryItem{ProductId: it.ProductID, Quantity: int32(it.Quantity)})
	}
	_, err := c.api.ReserveInventory(ctx, req)
	return translate(err)
}

// ReleaseInventory puts the items of an order back. It is safe to repeat.
func (c *ProductClient) ReleaseInventory(ctx context.Context, orderID string) error {
	ctx, cancel := context.WithTimeout(ctx, catalogueTimeout)
	defer cancel()

	_, err := c.api.ReleaseInventory(ctx, &productpb.ReleaseInventoryRequest{OrderId: orderID})
	return translate(err)
}

// PaymentClient implements saga.PaymentServiceClient.
type PaymentClient struct {
	api paymentpb.PaymentServiceClient
}

// NewPaymentClient creates a client on the given connection.
func NewPaymentClient(conn grpc.ClientConnInterface) *PaymentClient {
	return &PaymentClient{api: paymentpb.NewPaymentServiceClient(conn)}
}

// ProcessPayment charges the customer, at most once per order.
func (c *PaymentClient) ProcessPayment(ctx context.Context, order *model.Order, paymentMethodID string) (*saga.PaymentResult, error) {
	ctx, cancel := context.WithTimeout(ctx, paymentTimeout)
	defer cancel()

	resp, err := c.api.ProcessPayment(ctx, &paymentpb.ProcessPaymentRequest{
		OrderId:         order.ID,
		UserId:          order.UserID,
		Amount:          int64(math.Round(order.TotalAmount * 100)),
		Currency:        model.Currency,
		PaymentMethodId: paymentMethodID,
		IdempotencyKey:  "order:" + order.ID,
		CustomerEmail:   order.CustomerEmail,
		CustomerName:    order.CustomerName,
	})
	if err != nil {
		return nil, translate(err)
	}
	result := &saga.PaymentResult{PaymentID: resp.GetPaymentId(), ClientSecret: resp.GetClientSecret()}
	switch resp.GetStatus() {
	case "succeeded":
		result.Completed = true
	case "processing":
	default:
		return nil, fmt.Errorf("%w: payment %s", model.ErrRejected, resp.GetStatus())
	}
	return result, nil
}

// RefundPayment gives everything back. It is safe to repeat.
func (c *PaymentClient) RefundPayment(ctx context.Context, paymentID, reason string) error {
	ctx, cancel := context.WithTimeout(ctx, paymentTimeout)
	defer cancel()

	_, err := c.api.RefundPayment(ctx, &paymentpb.RefundPaymentRequest{PaymentId: paymentID, Reason: reason})
	return translate(err)
}

// translate keeps the reason when the other service refused the request, as
// opposed to being broken or out of reach.
func translate(err error) error {
	switch st := status.Convert(err); st.Code() {
	case codes.OK:
		return nil
	case codes.InvalidArgument, codes.NotFound, codes.FailedPrecondition:
		return fmt.Errorf("%w: %s", model.ErrRejected, st.Message())
	default:
		return err
	}
}
