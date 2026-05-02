package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"payment-service/internal/messaging"
	"payment-service/internal/repository"
	grpctransport "payment-service/internal/transport/grpc"
	httptransport "payment-service/internal/transport/http"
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

	rabbitmqURL := getEnv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/")
	publisher, err := messaging.NewRabbitMQPublisher(rabbitmqURL)
	if err != nil {
		log.Fatalf("Failed to connect to RabbitMQ: %v", err)
	}
	defer publisher.Close()

	paymentRepository := repository.NewPostgresPaymentRepository(databaseConnection)
	paymentUseCase := usecase.NewPaymentUseCase(paymentRepository, publisher)

	paymentHttpHandler := httptransport.NewPaymentHandler(paymentUseCase)
	paymentGrpcHandler := grpctransport.NewPaymentGrpcHandler(paymentUseCase)

	router := gin.Default()
	router.GET("/payments/:order_id", paymentHttpHandler.GetPaymentStatus)

	grpcPort := getEnv("PAYMENT_GRPC_PORT", "50051")
	grpcServerPort := ":" + grpcPort

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(grpctransport.LoggingInterceptor),
	)
	pb.RegisterPaymentServiceServer(grpcServer, paymentGrpcHandler)

	grpcListener, err := net.Listen("tcp", grpcServerPort)
	if err != nil {
		log.Fatalf("Failed to listen for gRPC: %v", err)
	}

	go func() {
		log.Printf("Payment gRPC Service starting on %s", grpcServerPort)
		if err := grpcServer.Serve(grpcListener); err != nil {
			log.Fatalf("Failed to serve gRPC: %v", err)
		}
	}()

	restPort := ":8082"
	httpServer := &http.Server{
		Addr:    restPort,
		Handler: router,
	}

	go func() {
		log.Printf("Payment REST Service starts on %s", restPort)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Failed to run payment REST service: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down payment service...")
	grpcServer.GracefulStop()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	httpServer.Shutdown(ctx)
}
