package grpc

import (
	"context"
	pb "github.com/hpns47/contracts/payment"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"payment-service/internal/usecase"
)

type PaymentGrpcHandler struct {
	pb.UnimplementedPaymentServiceServer
	useCase *usecase.PaymentUseCase
}

func NewPaymentGrpcHandler(useCase *usecase.PaymentUseCase) *PaymentGrpcHandler {
	return &PaymentGrpcHandler{useCase: useCase}
}

func (h *PaymentGrpcHandler) GetPaymentStats(ctx context.Context, req *pb.GetPaymentStatsRequest) (*pb.PaymentStats, error) {
	stats, err := h.useCase.GetPaymentStats()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get payment stats: %v", err)
	}
	return &pb.PaymentStats{
		TotalCount:      stats.TotalCount,
		AuthorizedCount: stats.AuthorizedCount,
		DeclinedCount:   stats.DeclinedCount,
		TotalAmount:     stats.TotalAmount,
	}, nil
}

func (h *PaymentGrpcHandler) ProcessPayment(ctx context.Context, req *pb.PaymentRequest) (*pb.PaymentResponse, error) {
	if req.Amount <= 0 {
		return nil, status.Error(codes.InvalidArgument, "amount must be greater than zero")
	}
	if req.OrderId == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}

	payment, err := h.useCase.ProcessPayment(req.OrderId, req.Amount)

	if err != nil && payment == nil {
		return nil, status.Errorf(codes.Internal, "internal error: %v", err)
	}

	if err != nil && payment != nil {
        // Declined case
		return &pb.PaymentResponse{
			Id:            payment.ID,
			OrderId:       payment.OrderID,
			TransactionId: payment.TransactionID,
			Amount:        payment.Amount,
			Status:        payment.Status,
			CreatedAt:     timestamppb.New(payment.CreatedAt),
		}, status.Errorf(codes.FailedPrecondition, "payment declined: %v", err)
	}

	return &pb.PaymentResponse{
		Id:            payment.ID,
		OrderId:       payment.OrderID,
		TransactionId: payment.TransactionID,
		Amount:        payment.Amount,
		Status:        payment.Status,
		CreatedAt:     timestamppb.New(payment.CreatedAt),
	}, nil
}
