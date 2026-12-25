// Package grpc exposes orders to the other services, read-only.
package grpc

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/pb/orderpb"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/service"
)

// OrderGRPCServer implements the OrderService of proto/order.proto.
type OrderGRPCServer struct {
	orderpb.UnimplementedOrderServiceServer
	orderService *service.OrderService
}

// GetOrder handles the GetOrder RPC.
func (s *OrderGRPCServer) GetOrder(ctx context.Context, req *orderpb.GetOrderRequest) (*orderpb.OrderResponse, error) {
	order, err := s.orderService.GetOrder(ctx, req.GetId())
	if errors.Is(err, model.ErrNotFound) {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	if err != nil {
		log.Printf("GetOrder: %v", err)
		return nil, status.Error(codes.Internal, "internal error")
	}
	return &orderpb.OrderResponse{Order: toProto(order)}, nil
}

// ListOrders handles the ListOrders RPC.
func (s *OrderGRPCServer) ListOrders(ctx context.Context, req *orderpb.ListOrdersRequest) (*orderpb.ListOrdersResponse, error) {
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	orders, err := s.orderService.ListOrders(ctx, req.GetUserId())
	if err != nil {
		log.Printf("ListOrders: %v", err)
		return nil, status.Error(codes.Internal, "internal error")
	}
	resp := &orderpb.ListOrdersResponse{}
	for _, o := range orders {
		resp.Orders = append(resp.Orders, toProto(o))
	}
	return resp, nil
}

func toProto(o *model.Order) *orderpb.Order {
	p := &orderpb.Order{
		Id:           o.ID,
		UserId:       o.UserID,
		TotalAmount:  o.TotalAmount,
		ShippingCost: o.ShippingCost,
		Tax:          o.Tax,
		Status:       o.Status,
		PaymentId:    o.PaymentID,
		ShippingAddress: &orderpb.ShippingAddress{
			Street:  o.ShippingAddress.Street,
			City:    o.ShippingAddress.City,
			State:   o.ShippingAddress.State,
			ZipCode: o.ShippingAddress.ZipCode,
			Country: o.ShippingAddress.Country,
		},
		CreatedAt: o.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: o.UpdatedAt.UTC().Format(time.RFC3339),
	}
	for _, it := range o.Items {
		p.Items = append(p.Items, &orderpb.OrderItem{
			ProductId:   it.ProductID,
			ProductName: it.ProductName,
			Quantity:    int32(it.Quantity),
			UnitPrice:   it.UnitPrice,
			TotalPrice:  it.TotalPrice,
		})
	}
	return p
}

// StartGRPCServer starts the gRPC server on the given port.
func StartGRPCServer(port string, orderService *service.OrderService) (*grpc.Server, error) {
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on port %s: %w", port, err)
	}

	s := grpc.NewServer()
	orderpb.RegisterOrderServiceServer(s, &OrderGRPCServer{orderService: orderService})
	reflection.Register(s)

	go func() {
		log.Printf("gRPC server listening on port %s", port)
		if err := s.Serve(lis); err != nil {
			log.Printf("gRPC server error: %v", err)
		}
	}()

	return s, nil
}
