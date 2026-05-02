package repository

import (
	"context"
	"order-service/internal/domain"
	pb "github.com/hpns47/contracts/payment"
	"google.golang.org/grpc"
	"time"
)

type GrpcPaymentClient struct {
	client pb.PaymentServiceClient
}

func NewGrpcPaymentClient(conn *grpc.ClientConn) domain.PaymentClient {
	return &GrpcPaymentClient{
		client: pb.NewPaymentServiceClient(conn),
	}
}

func (c *GrpcPaymentClient) AuthorizePayment(orderID string, amount int64) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	req := &pb.PaymentRequest{
		OrderId: orderID,
		Amount:  amount,
	}

	res, err := c.client.ProcessPayment(ctx, req)
	if err != nil {
		return "", err
	}

	return res.TransactionId, nil
}
