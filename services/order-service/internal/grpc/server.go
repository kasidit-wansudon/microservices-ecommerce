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
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/service"
)

// -------- Protobuf-equivalent message types (no proto import) --------

// OrderItemProto mirrors the OrderItem protobuf message.
type OrderItemProto struct {
	ProductId   string  `protobuf:"bytes,1,opt,name=product_id,json=productId,proto3" json:"product_id,omitempty"`
	ProductName string  `protobuf:"bytes,2,opt,name=product_name,json=productName,proto3" json:"product_name,omitempty"`
	Quantity    int32   `protobuf:"varint,3,opt,name=quantity,proto3" json:"quantity,omitempty"`
	UnitPrice   float64 `protobuf:"fixed64,4,opt,name=unit_price,json=unitPrice,proto3" json:"unit_price,omitempty"`
	TotalPrice  float64 `protobuf:"fixed64,5,opt,name=total_price,json=totalPrice,proto3" json:"total_price,omitempty"`
}

// ShippingAddressProto mirrors the ShippingAddress protobuf message.
type ShippingAddressProto struct {
	Street  string `protobuf:"bytes,1,opt,name=street,proto3" json:"street,omitempty"`
	City    string `protobuf:"bytes,2,opt,name=city,proto3" json:"city,omitempty"`
	State   string `protobuf:"bytes,3,opt,name=state,proto3" json:"state,omitempty"`
	ZipCode string `protobuf:"bytes,4,opt,name=zip_code,json=zipCode,proto3" json:"zip_code,omitempty"`
	Country string `protobuf:"bytes,5,opt,name=country,proto3" json:"country,omitempty"`
}

// OrderProto mirrors the Order protobuf message.
type OrderProto struct {
	Id              string                `protobuf:"bytes,1,opt,name=id,proto3" json:"id,omitempty"`
	UserId          string                `protobuf:"bytes,2,opt,name=user_id,json=userId,proto3" json:"user_id,omitempty"`
	Items           []*OrderItemProto     `protobuf:"bytes,3,rep,name=items,proto3" json:"items,omitempty"`
	TotalAmount     float64               `protobuf:"fixed64,4,opt,name=total_amount,json=totalAmount,proto3" json:"total_amount,omitempty"`
	ShippingCost    float64               `protobuf:"fixed64,5,opt,name=shipping_cost,json=shippingCost,proto3" json:"shipping_cost,omitempty"`
	Tax             float64               `protobuf:"fixed64,6,opt,name=tax,proto3" json:"tax,omitempty"`
	Status          string                `protobuf:"bytes,7,opt,name=status,proto3" json:"status,omitempty"`
	PaymentId       string                `protobuf:"bytes,8,opt,name=payment_id,json=paymentId,proto3" json:"payment_id,omitempty"`
	ShippingAddress *ShippingAddressProto `protobuf:"bytes,9,opt,name=shipping_address,json=shippingAddress,proto3" json:"shipping_address,omitempty"`
	CreatedAt       *timestamppb.Timestamp `protobuf:"bytes,10,opt,name=created_at,json=createdAt,proto3" json:"created_at,omitempty"`
	UpdatedAt       *timestamppb.Timestamp `protobuf:"bytes,11,opt,name=updated_at,json=updatedAt,proto3" json:"updated_at,omitempty"`
}

// GetOrderRequest is the request for GetOrder RPC.
type GetOrderRequest struct {
	Id string `protobuf:"bytes,1,opt,name=id,proto3" json:"id,omitempty"`
}

// GetOrderResponse is the response for GetOrder RPC.
type GetOrderResponse struct {
	Order *OrderProto `protobuf:"bytes,1,opt,name=order,proto3" json:"order,omitempty"`
}

// ListOrdersRequest is the request for ListOrders RPC.
type ListOrdersRequest struct {
	UserId string `protobuf:"bytes,1,opt,name=user_id,json=userId,proto3" json:"user_id,omitempty"`
}

// ListOrdersResponse is the response for ListOrders RPC.
type ListOrdersResponse struct {
	Orders []*OrderProto `protobuf:"bytes,1,rep,name=orders,proto3" json:"orders,omitempty"`
}

// -------- gRPC server --------

// OrderGRPCServer implements a gRPC server for the order service.
// It deliberately avoids importing generated proto stubs and instead registers
// itself using the generic grpc.ServiceDesc mechanism.
type OrderGRPCServer struct {
	orderService *service.OrderService
}

// NewOrderGRPCServer creates a new gRPC server backed by the given service.
func NewOrderGRPCServer(orderService *service.OrderService) *OrderGRPCServer {
	return &OrderGRPCServer{orderService: orderService}
}

// GetOrder handles the GetOrder RPC.
func (s *OrderGRPCServer) GetOrder(ctx context.Context, req *GetOrderRequest) (*GetOrderResponse, error) {
	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "order id is required")
	}

	order, err := s.orderService.GetOrder(ctx, req.Id)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "order not found: %v", err)
	}

	return &GetOrderResponse{Order: toOrderProto(order)}, nil
}

// ListOrders handles the ListOrders RPC.
func (s *OrderGRPCServer) ListOrders(ctx context.Context, req *ListOrdersRequest) (*ListOrdersResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}

	orders, err := s.orderService.ListOrders(ctx, req.UserId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list orders: %v", err)
	}

	protoOrders := make([]*OrderProto, len(orders))
	for i, o := range orders {
		protoOrders[i] = toOrderProto(o)
	}

	return &ListOrdersResponse{Orders: protoOrders}, nil
}

// toOrderProto converts the domain model to the proto-equivalent struct.
func toOrderProto(o *model.Order) *OrderProto {
	items := make([]*OrderItemProto, len(o.Items))
	for i, item := range o.Items {
		items[i] = &OrderItemProto{
			ProductId:   item.ProductID,
			ProductName: item.ProductName,
			Quantity:    int32(item.Quantity),
			UnitPrice:   item.UnitPrice,
			TotalPrice:  item.TotalPrice,
		}
	}

	return &OrderProto{
		Id:           o.ID,
		UserId:       o.UserID,
		Items:        items,
		TotalAmount:  o.TotalAmount,
		ShippingCost: o.ShippingCost,
		Tax:          o.Tax,
		Status:       o.Status,
		PaymentId:    o.PaymentID,
		ShippingAddress: &ShippingAddressProto{
			Street:  o.ShippingAddress.Street,
			City:    o.ShippingAddress.City,
			State:   o.ShippingAddress.State,
			ZipCode: o.ShippingAddress.ZipCode,
			Country: o.ShippingAddress.Country,
		},
		CreatedAt: timestamppb.New(o.CreatedAt),
		UpdatedAt: timestamppb.New(o.UpdatedAt),
	}
}

// -------- Service descriptor (avoids proto import) --------

// _OrderService_serviceDesc is the grpc.ServiceDesc for the OrderService.
var _OrderService_serviceDesc = grpc.ServiceDesc{
	ServiceName: "order.OrderService",
	HandlerType: (*OrderGRPCServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "GetOrder",
			Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
				in := new(GetOrderRequest)
				if err := dec(in); err != nil {
					return nil, err
				}
				if interceptor == nil {
					return srv.(*OrderGRPCServer).GetOrder(ctx, in)
				}
				info := &grpc.UnaryServerInfo{
					Server:     srv,
					FullMethod: "/order.OrderService/GetOrder",
				}
				handler := func(ctx context.Context, req interface{}) (interface{}, error) {
					return srv.(*OrderGRPCServer).GetOrder(ctx, req.(*GetOrderRequest))
				}
				return interceptor(ctx, in, info, handler)
			},
		},
		{
			MethodName: "ListOrders",
			Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
				in := new(ListOrdersRequest)
				if err := dec(in); err != nil {
					return nil, err
				}
				if interceptor == nil {
					return srv.(*OrderGRPCServer).ListOrders(ctx, in)
				}
				info := &grpc.UnaryServerInfo{
					Server:     srv,
					FullMethod: "/order.OrderService/ListOrders",
				}
				handler := func(ctx context.Context, req interface{}) (interface{}, error) {
					return srv.(*OrderGRPCServer).ListOrders(ctx, req.(*ListOrdersRequest))
				}
				return interceptor(ctx, in, info, handler)
			},
		},
	},
	Streams:  []grpc.StreamDesc{},
	Metadata: "order_service.proto",
}

// Start launches the gRPC server on the given port. It blocks until the
// server is stopped.
func (s *OrderGRPCServer) Start(port string) error {
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("failed to listen on port %s: %w", port, err)
	}

	grpcServer := grpc.NewServer()
	grpcServer.RegisterService(&_OrderService_serviceDesc, s)
	reflection.Register(grpcServer)

	log.Printf("gRPC server listening on :%s", port)
	return grpcServer.Serve(lis)
}
