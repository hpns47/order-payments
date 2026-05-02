package usecase

import (
	"errors"
	"log"
	"payment-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

type PaymentUseCase struct {
	paymentRepository domain.PaymentRepository
	eventPublisher    domain.EventPublisher
}

func NewPaymentUseCase(repository domain.PaymentRepository, publisher domain.EventPublisher) *PaymentUseCase {
	return &PaymentUseCase{
		paymentRepository: repository,
		eventPublisher:    publisher,
	}
}

func (useCase *PaymentUseCase) ProcessPayment(orderID string, amount int64) (*domain.Payment, error) {
	status := "Authorized"
	if amount > 100000 {
		status = "Declined"
	}

	payment := &domain.Payment{
		ID:            uuid.New().String(),
		OrderID:       orderID,
		TransactionID: uuid.New().String(),
		Amount:        amount,
		Status:        status,
		CreatedAt:     time.Now(),
	}

	if err := useCase.paymentRepository.Save(payment); err != nil {
		return nil, err
	}

	if status == "Declined" {
		return payment, errors.New("payment declined: limit exceeded")
	}

	event := &domain.PaymentEvent{
		EventID:       payment.ID,
		OrderID:       payment.OrderID,
		Amount:        payment.Amount,
		CustomerEmail: "user@example.com",
		Status:        payment.Status,
	}
	if err := useCase.eventPublisher.PublishPaymentEvent(event); err != nil {
		log.Printf("Failed to publish payment event for order %s: %v", orderID, err)
	}

	return payment, nil
}

func (useCase *PaymentUseCase) GetPaymentByOrder(orderID string) (*domain.Payment, error) {
	return useCase.paymentRepository.GetByOrderID(orderID)
}

func (useCase *PaymentUseCase) GetPaymentStats() (*domain.PaymentStats, error) {
	return useCase.paymentRepository.GetStats()
}
