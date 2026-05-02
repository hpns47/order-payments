package main

import (
	"database/sql"
	"fmt"
	"log"
	"net"
	"os"

	"order-service/internal/repository"
	httptransport "order-service/internal/transport/http"
	grpctransport "order-service/internal/transport/grpc"
	"order-service/internal/usecase"
	pb "github.com/hpns47/contracts/order"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq" 
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func main() {
	databaseHost := getEnv("DB_HOST", "localhost")
	databasePort := getEnv("DB_PORT", "5436")
	databaseUser := getEnv("DB_USER", "postgres")
	databasePassword := getEnv("DB_PASSWORD", "1234")
	databaseName := getEnv("DB_NAME", "order_db")

	dataSourceName := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		databaseHost, databasePort, databaseUser, databasePassword, databaseName)

	databaseConnection, err := sql.Open("postgres", dataSourceName)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer databaseConnection.Close()

	if err := databaseConnection.Ping(); err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	orderRepository := repository.NewPostgresOrderRepository(databaseConnection)

	paymentGrpcAddr := os.Getenv("PAYMENT_GRPC_ADDR")
	if paymentGrpcAddr == "" {
		paymentGrpcAddr = "localhost:50051"
	}

	paymentConn, err := grpc.Dial(paymentGrpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect to payment service: %v", err)
	}
	defer paymentConn.Close()

	paymentClient := repository.NewGrpcPaymentClient(paymentConn)
	orderUseCase := usecase.NewOrderUseCase(orderRepository, paymentClient)

	orderHttpHandler := httptransport.NewOrderHandler(orderUseCase)
	orderGrpcHandler := grpctransport.NewOrderGrpcHandler(dataSourceName)

	router := gin.Default()

	router.POST("/orders", orderHttpHandler.CreateOrder)
	router.GET("/orders", orderHttpHandler.ListOrdersByAmountRange)
	router.GET("/orders/:id", orderHttpHandler.GetOrder)
	router.PATCH("/orders/:id/cancel", orderHttpHandler.CancelOrder)

	orderGrpcPort := os.Getenv("ORDER_GRPC_PORT")
	if orderGrpcPort == "" {
		orderGrpcPort = "50052"
	}
	grpcServerPort := ":" + orderGrpcPort
	
	grpcServer := grpc.NewServer()
	pb.RegisterOrderServiceServer(grpcServer, orderGrpcHandler)
	
	listener, err := net.Listen("tcp", grpcServerPort)
	if err != nil {
		log.Fatalf("Failed to listen for gRPC: %v", err)
	}
	
	go func() {
		log.Printf("Order Stream gRPC Service starting on %s", grpcServerPort)
		if err := grpcServer.Serve(listener); err != nil {
			log.Fatalf("Failed to serve gRPC: %v", err)
		}
	}()

	serverPort := ":8081"
	log.Printf("Order Service is running on %s", serverPort)
	if err := router.Run(serverPort); err != nil {
		log.Fatalf("Failed to run server: %v", err)
	}
}