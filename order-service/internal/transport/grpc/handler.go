package grpc

import (
	"encoding/json"
	"log"
	"time"

	pb "github.com/hpns47/contracts/order"
	"github.com/lib/pq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type OrderGrpcHandler struct {
	pb.UnimplementedOrderServiceServer
	dataSourceName string
}

func NewOrderGrpcHandler(dsn string) *OrderGrpcHandler {
	return &OrderGrpcHandler{
		dataSourceName: dsn,
	}
}

type OrderUpdate struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (h *OrderGrpcHandler) SubscribeToOrderUpdates(req *pb.OrderRequest, stream pb.OrderService_SubscribeToOrderUpdatesServer) error {
	if req.OrderId == "" {
		return status.Error(codes.InvalidArgument, "order_id is required")
	}

	log.Printf("Client subscribed to order updates for: %s", req.OrderId)

	listener := pq.NewListener(h.dataSourceName, 10*time.Second, time.Minute, func(ev pq.ListenerEventType, err error) {
		if err != nil {
			log.Printf("Listener error: %v", err)
		}
	})
	defer listener.Close()

	if err := listener.Listen("order_updates"); err != nil {
		return status.Errorf(codes.Internal, "failed to listen to db events: %v", err)
	}

	for {
		select {
		case <-stream.Context().Done():
			log.Printf("Client disconnected from updates for: %s", req.OrderId)
			return nil
		case notification := <-listener.Notify:
			if notification == nil {
				continue
			}
			
			var update OrderUpdate
			if err := json.Unmarshal([]byte(notification.Extra), &update); err != nil {
				log.Printf("Failed to unmarshal update: %v", err)
				continue
			}

			if update.ID == req.OrderId {
				err := stream.Send(&pb.OrderStatusUpdate{
					OrderId: update.ID,
					Status:  update.Status,
				})
				if err != nil {
					return status.Errorf(codes.Internal, "failed to send stream: %v", err)
				}
			}
		}
	}
}
