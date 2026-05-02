package main

import (
	"log"
	"notification-service/internal/consumer"
	"os"
	"os/signal"
	"syscall"
)

func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func main() {
	rabbitmqURL := getEnv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/")

	notificationConsumer, err := consumer.NewRabbitMQConsumer(rabbitmqURL)
	if err != nil {
		log.Fatalf("Failed to create notification consumer: %v", err)
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		if err := notificationConsumer.Start(); err != nil {
			log.Printf("Consumer stopped with error: %v", err)
		}
	}()

	<-quit
	notificationConsumer.Stop()
}
