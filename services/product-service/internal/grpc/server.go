// Package grpc exposes the catalogue to the other services.
package grpc

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/pb/productpb"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/service"
)

// ProductGRPCServer implements the ProductService of proto/product.proto.
type ProductGRPCServer struct {
	productpb.UnimplementedProductServiceServer
	service *service.ProductService
}

// NewProductGRPCServer creates a new ProductGRPCServer.
func NewProductGRPCServer(svc *service.ProductService) *ProductGRPCServer {
	return &ProductGRPCServer{service: svc}
}

// GetProduct returns name, price and availability of one product.
func (s *ProductGRPCServer) GetProduct(ctx context.Context, req *productpb.GetProductRequest) (*productpb.ProductResponse, error) {
	p, err := s.service.GetProduct(ctx, req.GetId())
	if err != nil {
		return nil, toStatus(err)
	}
	return &productpb.ProductResponse{Product: &productpb.Product{
		Id:     p.ID,
		Name:   p.Name,
		Price:  p.Price,
		Stock:  int32(p.Stock),
		Sku:    p.SKU,
		Active: p.Active,
	}}, nil
}

// CheckInventory reports whether the requested quantity is in stock.
func (s *ProductGRPCServer) CheckInventory(ctx context.Context, req *productpb.CheckInventoryRequest) (*productpb.CheckInventoryResponse, error) {
	stock, err := s.service.CheckInventory(ctx, req.GetProductId())
	if err != nil {
		return nil, toStatus(err)
	}
	return &productpb.CheckInventoryResponse{
		Available:    stock >= int(req.GetQuantity()),
		CurrentStock: int32(stock),
	}, nil
}

// ReserveInventory takes all items of an order out of stock, or none.
func (s *ProductGRPCServer) ReserveInventory(ctx context.Context, req *productpb.ReserveInventoryRequest) (*productpb.ReserveInventoryResponse, error) {
	items := make([]model.InventoryItem, 0, len(req.GetItems()))
	for _, it := range req.GetItems() {
		items = append(items, model.InventoryItem{ProductID: it.GetProductId(), Quantity: int(it.GetQuantity())})
	}
	if err := s.service.ReserveInventory(ctx, req.GetOrderId(), items); err != nil {
		return nil, toStatus(err)
	}
	return &productpb.ReserveInventoryResponse{}, nil
}

// ReleaseInventory puts the items of an order back into stock.
func (s *ProductGRPCServer) ReleaseInventory(ctx context.Context, req *productpb.ReleaseInventoryRequest) (*productpb.ReleaseInventoryResponse, error) {
	if err := s.service.ReleaseInventory(ctx, req.GetOrderId()); err != nil {
		return nil, toStatus(err)
	}
	return &productpb.ReleaseInventoryResponse{}, nil
}

func toStatus(err error) error {
	switch {
	case errors.Is(err, model.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, model.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, model.ErrInsufficientStock):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		log.Printf("internal error: %v", err)
		return status.Error(codes.Internal, "internal error")
	}
}

// StartGRPCServer starts the gRPC server on the given port.
func StartGRPCServer(port string, svc *service.ProductService) (*grpc.Server, error) {
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on port %s: %w", port, err)
	}

	grpcServer := grpc.NewServer()
	productpb.RegisterProductServiceServer(grpcServer, NewProductGRPCServer(svc))
	reflection.Register(grpcServer)

	go func() {
		log.Printf("gRPC server listening on port %s", port)
		if err := grpcServer.Serve(lis); err != nil {
			log.Printf("gRPC server error: %v", err)
		}
	}()

	return grpcServer, nil
}
