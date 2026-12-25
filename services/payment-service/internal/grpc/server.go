// Package grpc exposes payments to the order service.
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

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/pb/paymentpb"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/service"
)

// PaymentGRPCServer implements the PaymentService of proto/payment.proto.
type PaymentGRPCServer struct {
	paymentpb.UnimplementedPaymentServiceServer
	paymentService *service.PaymentService
}

// NewPaymentGRPCServer creates a new PaymentGRPCServer.
func NewPaymentGRPCServer(paymentService *service.PaymentService) *PaymentGRPCServer {
	return &PaymentGRPCServer{paymentService: paymentService}
}

// ProcessPayment charges the customer of an order.
func (s *PaymentGRPCServer) ProcessPayment(ctx context.Context, req *paymentpb.ProcessPaymentRequest) (*paymentpb.ProcessPaymentResponse, error) {
	resp, err := s.paymentService.ProcessPayment(ctx, &model.ProcessPaymentRequest{
		OrderID:         req.GetOrderId(),
		UserID:          req.GetUserId(),
		Amount:          req.GetAmount(),
		Currency:        req.GetCurrency(),
		PaymentMethodID: req.GetPaymentMethodId(),
		IdempotencyKey:  req.GetIdempotencyKey(),
		CustomerEmail:   req.GetCustomerEmail(),
		CustomerName:    req.GetCustomerName(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &paymentpb.ProcessPaymentResponse{
		PaymentId:    resp.PaymentID,
		ClientSecret: resp.ClientSecret,
		Status:       resp.Status,
	}, nil
}

// GetPayment returns one payment.
func (s *PaymentGRPCServer) GetPayment(ctx context.Context, req *paymentpb.GetPaymentRequest) (*paymentpb.PaymentResponse, error) {
	return paymentResponse(s.paymentService.GetPayment(ctx, req.GetId()))
}

// GetPaymentByOrderID returns the latest payment of an order.
func (s *PaymentGRPCServer) GetPaymentByOrderID(ctx context.Context, req *paymentpb.GetPaymentByOrderIDRequest) (*paymentpb.PaymentResponse, error) {
	return paymentResponse(s.paymentService.GetPaymentByOrderID(ctx, req.GetOrderId()))
}

// RefundPayment gives money back, or cancels a payment that is not completed.
func (s *PaymentGRPCServer) RefundPayment(ctx context.Context, req *paymentpb.RefundPaymentRequest) (*paymentpb.RefundResponse, error) {
	refund, err := s.paymentService.RefundPayment(ctx, req.GetPaymentId(), &model.RefundRequest{
		Amount: req.GetAmount(),
		Reason: req.GetReason(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &paymentpb.RefundResponse{RefundId: refund.ID, Amount: refund.Amount, Status: refund.Status}, nil
}

func paymentResponse(p *model.Payment, err error) (*paymentpb.PaymentResponse, error) {
	if err != nil {
		return nil, toStatus(err)
	}
	return &paymentpb.PaymentResponse{Payment: &paymentpb.Payment{
		Id:                    p.ID,
		OrderId:               p.OrderID,
		UserId:                p.UserID,
		Amount:                p.Amount,
		Currency:              p.Currency,
		Status:                p.Status,
		StripePaymentIntentId: p.StripePaymentIntentID,
	}}, nil
}

func toStatus(err error) error {
	switch {
	case errors.Is(err, model.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, model.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, model.ErrDeclined), errors.Is(err, model.ErrRefused):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		log.Printf("internal error: %v", err)
		return status.Error(codes.Internal, "internal error")
	}
}

// StartGRPCServer starts the gRPC server on the given port.
func StartGRPCServer(port string, paymentService *service.PaymentService) (*grpc.Server, error) {
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on port %s: %w", port, err)
	}

	s := grpc.NewServer()
	paymentpb.RegisterPaymentServiceServer(s, NewPaymentGRPCServer(paymentService))
	reflection.Register(s)

	go func() {
		log.Printf("gRPC server listening on port %s", port)
		if err := s.Serve(lis); err != nil {
			log.Printf("gRPC server error: %v", err)
		}
	}()

	return s, nil
}
