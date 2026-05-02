package consumer

import (
	"encoding/json"
	"fmt"
	"log"
	"notification-service/internal/domain"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	queueName  = "payment.completed"
	dlxName    = "payment.dlx"
	dlqName    = "payment.completed.dlq"
	maxRetries = 3
)

type idempotencyStore struct {
	mu  sync.Mutex
	ids map[string]struct{}
}

func (store *idempotencyStore) isProcessed(eventID string) bool {
	store.mu.Lock()
	defer store.mu.Unlock()
	_, exists := store.ids[eventID]
	return exists
}

func (store *idempotencyStore) markProcessed(eventID string) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.ids[eventID] = struct{}{}
}

type retryStore struct {
	mu     sync.Mutex
	counts map[string]int
}

func (store *retryStore) increment(eventID string) int {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.counts[eventID]++
	return store.counts[eventID]
}

type RabbitMQConsumer struct {
	connection      *amqp.Connection
	channel         *amqp.Channel
	processedEvents *idempotencyStore
	retryCounts     *retryStore
	done            chan struct{}
}

func NewRabbitMQConsumer(amqpURL string) (*RabbitMQConsumer, error) {
	connection, err := amqp.Dial(amqpURL)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to RabbitMQ: %w", err)
	}

	channel, err := connection.Channel()
	if err != nil {
		connection.Close()
		return nil, fmt.Errorf("failed to open channel: %w", err)
	}

	if err := channel.ExchangeDeclare(dlxName, "fanout", true, false, false, false, nil); err != nil {
		channel.Close()
		connection.Close()
		return nil, fmt.Errorf("failed to declare DLX: %w", err)
	}

	if _, err := channel.QueueDeclare(dlqName, true, false, false, false, nil); err != nil {
		channel.Close()
		connection.Close()
		return nil, fmt.Errorf("failed to declare DLQ: %w", err)
	}

	if err := channel.QueueBind(dlqName, "", dlxName, false, nil); err != nil {
		channel.Close()
		connection.Close()
		return nil, fmt.Errorf("failed to bind DLQ to DLX: %w", err)
	}

	if _, err := channel.QueueDeclare(
		queueName,
		true,
		false,
		false,
		false,
		amqp.Table{"x-dead-letter-exchange": dlxName},
	); err != nil {
		channel.Close()
		connection.Close()
		return nil, fmt.Errorf("failed to declare queue: %w", err)
	}

	return &RabbitMQConsumer{
		connection:      connection,
		channel:         channel,
		processedEvents: &idempotencyStore{ids: make(map[string]struct{})},
		retryCounts:     &retryStore{counts: make(map[string]int)},
		done:            make(chan struct{}),
	}, nil
}

func (consumer *RabbitMQConsumer) Start() error {
	deliveries, err := consumer.channel.Consume(
		queueName,
		"",
		false,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to start consuming: %w", err)
	}

	log.Println("Notification service started, waiting for messages...")

	for {
		select {
		case msg, ok := <-deliveries:
			if !ok {
				return nil
			}
			consumer.handleMessage(msg)
		case <-consumer.done:
			return nil
		}
	}
}

func (consumer *RabbitMQConsumer) handleMessage(msg amqp.Delivery) {
	var event domain.PaymentEvent
	if err := json.Unmarshal(msg.Body, &event); err != nil {
		log.Printf("[Notification] Failed to unmarshal message: %v", err)
		msg.Nack(false, false)
		return
	}

	if consumer.processedEvents.isProcessed(event.EventID) {
		log.Printf("[Notification] Duplicate event %s skipped", event.EventID)
		msg.Ack(false)
		return
	}

	if event.OrderID == "fail-order" {
		retries := consumer.retryCounts.increment(event.EventID)
		log.Printf("[Notification] Processing failed for event %s (attempt %d/%d)", event.EventID, retries, maxRetries)
		if retries >= maxRetries {
			log.Printf("[Notification] Max retries reached for event %s, routing to DLQ", event.EventID)
			msg.Nack(false, false)
			return
		}
		msg.Nack(false, true)
		return
	}

	log.Printf("[Notification] Sent email to %s for Order #%s. Amount: $%.2f",
		event.CustomerEmail, event.OrderID, float64(event.Amount)/100)

	consumer.processedEvents.markProcessed(event.EventID)
	msg.Ack(false)
}

func (consumer *RabbitMQConsumer) Stop() {
	close(consumer.done)
	consumer.channel.Close()
	consumer.connection.Close()
	log.Println("Notification service stopped gracefully")
}
