package main

import (
	"context"
	"log"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/hpns47/contracts/order"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatalf("Usage: go run main.go <order_id>")
	}
	orderID := os.Args[1]

	conn, err := grpc.Dial("localhost:50052", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("failed to connect: %v", err)
	}
	defer conn.Close()

	client := pb.NewOrderServiceClient(conn)

	req := &pb.OrderRequest{
		OrderId: orderID,
	}

	stream, err := client.SubscribeToOrderUpdates(context.Background(), req)
	if err != nil {
		log.Fatalf("failed to subscribe: %v", err)
	}

	log.Printf("Listening for order updates for: %s", orderID)

	for {
		update, err := stream.Recv()
		if err != nil {
			log.Fatalf("stream ended or errored: %v", err)
		}
		log.Printf("--> Received order update: ID=%s, Status=%s", update.OrderId, update.Status)
	}
}
