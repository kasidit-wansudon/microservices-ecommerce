package grpc

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/encoding"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/service"
)

func init() {
	// Register the JSON codec so gRPC can marshal/unmarshal our types
	// without requiring protobuf-generated code.
	encoding.RegisterCodec(JSONCodec{})
}

// JSONCodec is a gRPC codec that uses JSON for marshaling/unmarshaling.
// This allows us to define gRPC message types locally without proto generation.
type JSONCodec struct{}

// Marshal implements the encoding.Codec interface.
func (JSONCodec) Marshal(v interface{}) ([]byte, error) {
	return json.Marshal(v)
}

// Unmarshal implements the encoding.Codec interface.
func (JSONCodec) Unmarshal(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}

// Name returns the codec name. Returning "proto" overrides the default codec.
func (JSONCodec) Name() string {
	return "json"
}

// ProcessPaymentRequest is the gRPC request for processing a payment.
type ProcessPaymentRequest struct {
	OrderID        string `json:"order_id"`
	UserID         string `json:"user_id"`
	Amount         int64  `json:"amount"`
	Currency       string `json:"currency"`
	IdempotencyKey string `json:"idempotency_key"`
}

// ProcessPaymentResponse is the gRPC response after processing a payment.
type ProcessPaymentResponse struct {
	PaymentID    string `json:"payment_id"`
	ClientSecret string `json:"client_secret"`
	Status       string `json:"status"`
}

// GetPaymentRequest is the gRPC request for getting a payment by ID.
type GetPaymentRequest struct {
	PaymentID string `json:"payment_id"`
}

// GetPaymentByOrderIDRequest is the gRPC request for getting a payment by order ID.
type GetPaymentByOrderIDRequest struct {
	OrderID string `json:"order_id"`
}

// PaymentResponse is the gRPC response containing payment details.
type PaymentResponse struct {
	ID                    string `json:"id"`
	OrderID               string `json:"order_id"`
	UserID                string `json:"user_id"`
	Amount                int64  `json:"amount"`
	Currency              string `json:"currency"`
	Status                string `json:"status"`
	StripePaymentIntentID string `json:"stripe_payment_intent_id"`
}

// RefundPaymentRequest is the gRPC request for refunding a payment.
type RefundPaymentRequest struct {
	PaymentID string `json:"payment_id"`
	Amount    int64  `json:"amount"`
	Reason    string `json:"reason"`
}

// RefundResponse is the gRPC response for a refund operation.
type RefundResponse struct {
	RefundID       string `json:"refund_id"`
	PaymentID      string `json:"payment_id"`
	Amount         int64  `json:"amount"`
	Status         string `json:"status"`
	StripeRefundID string `json:"stripe_refund_id"`
}

// PaymentServiceServer defines the gRPC server interface for payments.
type PaymentServiceServer interface {
	ProcessPayment(ctx context.Context, req *ProcessPaymentRequest) (*ProcessPaymentResponse, error)
	GetPayment(ctx context.Context, req *GetPaymentRequest) (*PaymentResponse, error)
	GetPaymentByOrderID(ctx context.Context, req *GetPaymentByOrderIDRequest) (*PaymentResponse, error)
	RefundPayment(ctx context.Context, req *RefundPaymentRequest) (*RefundResponse, error)
}

// paymentServiceDesc is the gRPC service descriptor for the PaymentService.
// Defined locally instead of importing from proto/.
var paymentServiceDesc = grpc.ServiceDesc{
	ServiceName: "payment.PaymentService",
	HandlerType: (*PaymentServiceServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "ProcessPayment",
			Handler:    processPaymentHandler,
		},
		{
			MethodName: "GetPayment",
			Handler:    getPaymentHandler,
		},
		{
			MethodName: "GetPaymentByOrderID",
			Handler:    getPaymentByOrderIDHandler,
		},
		{
			MethodName: "RefundPayment",
			Handler:    refundPaymentHandler,
		},
	},
	Streams:  []grpc.StreamDesc{},
	Metadata: "payment.proto",
}

// PaymentGRPCServer implements the PaymentServiceServer interface.
type PaymentGRPCServer struct {
	paymentService *service.PaymentService
}

// NewPaymentGRPCServer creates a new PaymentGRPCServer.
func NewPaymentGRPCServer(paymentService *service.PaymentService) *PaymentGRPCServer {
	return &PaymentGRPCServer{paymentService: paymentService}
}

func (s *PaymentGRPCServer) ProcessPayment(ctx context.Context, req *ProcessPaymentRequest) (*ProcessPaymentResponse, error) {
	resp, err := s.paymentService.ProcessPayment(ctx, &model.ProcessPaymentRequest{
		OrderID:        req.OrderID,
		UserID:         req.UserID,
		Amount:         req.Amount,
		Currency:       req.Currency,
		IdempotencyKey: req.IdempotencyKey,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to process payment: %v", err)
	}
	return &ProcessPaymentResponse{
		PaymentID:    resp.PaymentID,
		ClientSecret: resp.ClientSecret,
		Status:       resp.Status,
	}, nil
}

func (s *PaymentGRPCServer) GetPayment(ctx context.Context, req *GetPaymentRequest) (*PaymentResponse, error) {
	payment, err := s.paymentService.GetPayment(ctx, req.PaymentID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get payment: %v", err)
	}
	if payment == nil {
		return nil, status.Errorf(codes.NotFound, "payment not found: %s", req.PaymentID)
	}
	return paymentToGRPC(payment), nil
}

func (s *PaymentGRPCServer) GetPaymentByOrderID(ctx context.Context, req *GetPaymentByOrderIDRequest) (*PaymentResponse, error) {
	payment, err := s.paymentService.GetPaymentByOrderID(ctx, req.OrderID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get payment: %v", err)
	}
	if payment == nil {
		return nil, status.Errorf(codes.NotFound, "payment not found for order: %s", req.OrderID)
	}
	return paymentToGRPC(payment), nil
}

func (s *PaymentGRPCServer) RefundPayment(ctx context.Context, req *RefundPaymentRequest) (*RefundResponse, error) {
	refundResult, err := s.paymentService.RefundPayment(ctx, req.PaymentID, &model.RefundRequest{
		Amount: req.Amount,
		Reason: req.Reason,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to refund payment: %v", err)
	}
	return &RefundResponse{
		RefundID:       refundResult.ID,
		PaymentID:      refundResult.PaymentID,
		Amount:         refundResult.Amount,
		Status:         refundResult.Status,
		StripeRefundID: refundResult.StripeRefundID,
	}, nil
}

func paymentToGRPC(p *model.Payment) *PaymentResponse {
	return &PaymentResponse{
		ID:                    p.ID,
		OrderID:               p.OrderID,
		UserID:                p.UserID,
		Amount:                p.Amount,
		Currency:              p.Currency,
		Status:                p.Status,
		StripePaymentIntentID: p.StripePaymentIntentID,
	}
}

// gRPC method handlers for the ServiceDesc.
func processPaymentHandler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	req := new(ProcessPaymentRequest)
	if err := dec(req); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(PaymentServiceServer).ProcessPayment(ctx, req)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/payment.PaymentService/ProcessPayment",
	}
	handler := func(ctx context.Context, r interface{}) (interface{}, error) {
		return srv.(PaymentServiceServer).ProcessPayment(ctx, r.(*ProcessPaymentRequest))
	}
	return interceptor(ctx, req, info, handler)
}

func getPaymentHandler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	req := new(GetPaymentRequest)
	if err := dec(req); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(PaymentServiceServer).GetPayment(ctx, req)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/payment.PaymentService/GetPayment",
	}
	handler := func(ctx context.Context, r interface{}) (interface{}, error) {
		return srv.(PaymentServiceServer).GetPayment(ctx, r.(*GetPaymentRequest))
	}
	return interceptor(ctx, req, info, handler)
}

func getPaymentByOrderIDHandler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	req := new(GetPaymentByOrderIDRequest)
	if err := dec(req); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(PaymentServiceServer).GetPaymentByOrderID(ctx, req)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/payment.PaymentService/GetPaymentByOrderID",
	}
	handler := func(ctx context.Context, r interface{}) (interface{}, error) {
		return srv.(PaymentServiceServer).GetPaymentByOrderID(ctx, r.(*GetPaymentByOrderIDRequest))
	}
	return interceptor(ctx, req, info, handler)
}

func refundPaymentHandler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	req := new(RefundPaymentRequest)
	if err := dec(req); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(PaymentServiceServer).RefundPayment(ctx, req)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/payment.PaymentService/RefundPayment",
	}
	handler := func(ctx context.Context, r interface{}) (interface{}, error) {
		return srv.(PaymentServiceServer).RefundPayment(ctx, r.(*RefundPaymentRequest))
	}
	return interceptor(ctx, req, info, handler)
}

// StartGRPCServer starts the gRPC server on the given port.
func StartGRPCServer(port string, paymentService *service.PaymentService) (*grpc.Server, error) {
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on port %s: %w", port, err)
	}

	s := grpc.NewServer()
	server := NewPaymentGRPCServer(paymentService)
	s.RegisterService(&paymentServiceDesc, server)
	reflection.Register(s)

	go func() {
		log.Printf("gRPC server listening on port %s", port)
		if err := s.Serve(lis); err != nil {
			log.Printf("gRPC server error: %v", err)
		}
	}()

	return s, nil
}
