package main

import (
	"database/sql"
	"fmt"
	"log"
	"net"
	"os"

	"payment-service/internal/repository"
	httptransport "payment-service/internal/transport/http"
	grpctransport "payment-service/internal/transport/grpc"
	"payment-service/internal/usecase"
	pb "github.com/hpns47/contracts/payment"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"google.golang.org/grpc"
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
	databaseName := getEnv("DB_NAME", "payment_db")

	dataSourceName := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		databaseHost, databasePort, databaseUser, databasePassword, databaseName)

	databaseConnection, err := sql.Open("postgres", dataSourceName)
	if err != nil {
		log.Fatalf("Failed to open payment db: %v", err)
	}
	defer databaseConnection.Close()

	if err := databaseConnection.Ping(); err != nil {
		log.Fatalf("Failed to ping payment db: %v", err)
	}

	paymentRepository := repository.NewPostgresPaymentRepository(databaseConnection)
	paymentUseCase := usecase.NewPaymentUseCase(paymentRepository)
	
	paymentHttpHandler := httptransport.NewPaymentHandler(paymentUseCase)
	paymentGrpcHandler := grpctransport.NewPaymentGrpcHandler(paymentUseCase)

	router := gin.Default()
	router.GET("/payments/:order_id", paymentHttpHandler.GetPaymentStatus)

	grpcPort := os.Getenv("PAYMENT_GRPC_PORT")
	if grpcPort == "" {
		grpcPort = "50051"
	}
	grpcServerPort := ":" + grpcPort
	
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(grpctransport.LoggingInterceptor),
	)
	pb.RegisterPaymentServiceServer(grpcServer, paymentGrpcHandler)
	
	listener, err := net.Listen("tcp", grpcServerPort)
	if err != nil {
		log.Fatalf("Failed to listen for gRPC: %v", err)
	}
	
	go func() {
		log.Printf("Payment gRPC Service starting on %s", grpcServerPort)
		if err := grpcServer.Serve(listener); err != nil {
			log.Fatalf("Failed to serve gRPC: %v", err)
		}
	}()

	serverPort := ":8082"
	log.Printf("Payment REST Service starts on %s", serverPort)
	if err := router.Run(serverPort); err != nil {
		log.Fatalf("Failed to run payment REST service: %v", err)
	}
}