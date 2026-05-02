package messaging

import (
	"encoding/json"
	"fmt"
	"payment-service/internal/domain"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	queueName = "payment.completed"
	dlxName   = "payment.dlx"
	dlqName   = "payment.completed.dlq"
)

type RabbitMQPublisher struct {
	connection *amqp.Connection
	channel    *amqp.Channel
}

func NewRabbitMQPublisher(amqpURL string) (*RabbitMQPublisher, error) {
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
		return nil, fmt.Errorf("failed to bind DLQ: %w", err)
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

	return &RabbitMQPublisher{connection: connection, channel: channel}, nil
}

func (publisher *RabbitMQPublisher) PublishPaymentEvent(event *domain.PaymentEvent) error {
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	return publisher.channel.Publish(
		"",
		queueName,
		false,
		false,
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         body,
		},
	)
}

func (publisher *RabbitMQPublisher) Close() {
	publisher.channel.Close()
	publisher.connection.Close()
}
