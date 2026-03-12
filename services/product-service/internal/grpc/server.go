package grpc

import (
	"context"
	"fmt"
	"log"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/service"
)

// ---- Inline proto-like message types ----
// These types implement proto.Message so they can be used with gRPC.
// In production, these would be generated from .proto files.

// GetProductRequest is the request message for GetProduct.
type GetProductRequest struct {
	state         [0]byte
	Id string
}

func (m *GetProductRequest) ProtoReflect() proto.Message { return nil }
func (m *GetProductRequest) Reset()                       {}
func (m *GetProductRequest) String() string               { return fmt.Sprintf("GetProductRequest{Id: %s}", m.Id) }
func (m *GetProductRequest) ProtoMessage()                {}

// ProductResponse is the response message for product operations.
type ProductResponse struct {
	state       [0]byte
	Id          string
	Name        string
	Description string
	Price       float64
	CategoryId  string
	Stock       int32
	Sku         string
	Active      bool
}

func (m *ProductResponse) ProtoReflect() proto.Message { return nil }
func (m *ProductResponse) Reset()                       {}
func (m *ProductResponse) String() string               { return fmt.Sprintf("ProductResponse{Id: %s}", m.Id) }
func (m *ProductResponse) ProtoMessage()                {}

// CheckInventoryRequest is the request for checking inventory.
type CheckInventoryRequest struct {
	state     [0]byte
	ProductId string
}

func (m *CheckInventoryRequest) ProtoReflect() proto.Message { return nil }
func (m *CheckInventoryRequest) Reset()                       {}
func (m *CheckInventoryRequest) String() string               { return "CheckInventoryRequest" }
func (m *CheckInventoryRequest) ProtoMessage()                {}

// CheckInventoryResponse is the response for inventory checks.
type CheckInventoryResponse struct {
	state     [0]byte
	ProductId string
	Stock     int32
	Available bool
}

func (m *CheckInventoryResponse) ProtoReflect() proto.Message { return nil }
func (m *CheckInventoryResponse) Reset()                       {}
func (m *CheckInventoryResponse) String() string               { return "CheckInventoryResponse" }
func (m *CheckInventoryResponse) ProtoMessage()                {}

// ReserveInventoryRequest is the request for reserving inventory.
type ReserveInventoryRequest struct {
	state     [0]byte
	ProductId string
	Quantity  int32
}

func (m *ReserveInventoryRequest) ProtoReflect() proto.Message { return nil }
func (m *ReserveInventoryRequest) Reset()                       {}
func (m *ReserveInventoryRequest) String() string               { return "ReserveInventoryRequest" }
func (m *ReserveInventoryRequest) ProtoMessage()                {}

// ReserveInventoryResponse is the response for inventory reservations.
type ReserveInventoryResponse struct {
	state   [0]byte
	Success bool
	Message string
}

func (m *ReserveInventoryResponse) ProtoReflect() proto.Message { return nil }
func (m *ReserveInventoryResponse) Reset()                       {}
func (m *ReserveInventoryResponse) String() string               { return "ReserveInventoryResponse" }
func (m *ReserveInventoryResponse) ProtoMessage()                {}

// ---- gRPC Server Implementation ----

// ProductGRPCServer implements the product gRPC service.
type ProductGRPCServer struct {
	service *service.ProductService
}

// NewProductGRPCServer creates a new ProductGRPCServer.
func NewProductGRPCServer(svc *service.ProductService) *ProductGRPCServer {
	return &ProductGRPCServer{service: svc}
}

// GetProduct retrieves a product by ID via gRPC.
func (s *ProductGRPCServer) GetProduct(ctx context.Context, productID string) (*model.Product, error) {
	if productID == "" {
		return nil, status.Error(codes.InvalidArgument, "product ID is required")
	}

	product, err := s.service.GetProduct(ctx, productID)
	if err != nil {
		if err.Error() == "product not found" {
			return nil, status.Error(codes.NotFound, "product not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return product, nil
}

// CheckInventory checks available stock via gRPC.
func (s *ProductGRPCServer) CheckInventory(ctx context.Context, productID string) (int, bool, error) {
	if productID == "" {
		return 0, false, status.Error(codes.InvalidArgument, "product ID is required")
	}

	stock, err := s.service.CheckInventory(ctx, productID)
	if err != nil {
		return 0, false, status.Error(codes.Internal, err.Error())
	}
	return stock, stock > 0, nil
}

// ReserveInventory reserves inventory for a product via gRPC.
func (s *ProductGRPCServer) ReserveInventory(ctx context.Context, productID string, quantity int) error {
	if productID == "" {
		return status.Error(codes.InvalidArgument, "product ID is required")
	}
	if quantity <= 0 {
		return status.Error(codes.InvalidArgument, "quantity must be greater than zero")
	}

	if err := s.service.ReserveInventory(ctx, productID, quantity); err != nil {
		return status.Error(codes.Internal, err.Error())
	}
	return nil
}

// StartGRPCServer starts the gRPC server on the given port.
// It registers a basic gRPC service with reflection enabled for service discovery.
// Full proto-based service registration should replace this when proto generation is set up.
func StartGRPCServer(port string, svc *service.ProductService) (*grpc.Server, error) {
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on port %s: %w", port, err)
	}

	grpcServer := grpc.NewServer()

	// Enable server reflection for service discovery and debugging tools
	reflection.Register(grpcServer)

	// Store the product gRPC server for direct method calls
	_ = NewProductGRPCServer(svc)

	log.Printf("gRPC server listening on port %s", port)
	log.Printf("Note: Full proto-based service registration pending proto generation setup")
	log.Printf("gRPC server supports reflection for service discovery")

	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			log.Printf("gRPC server error: %v", err)
		}
	}()

	return grpcServer, nil
}
