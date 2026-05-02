package usecase

import (
	"errors"
	"payment-service/internal/domain"

	"time"

	"github.com/google/uuid"
)

type PaymentUseCase struct {
	paymentRepository domain.PaymentRepository
}

func NewPaymentUseCase(repository domain.PaymentRepository) *PaymentUseCase {
	return &PaymentUseCase{paymentRepository: repository}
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

	return payment, nil
}

func (useCase *PaymentUseCase) GetPaymentByOrder(orderID string) (*domain.Payment, error) {
	return useCase.paymentRepository.GetByOrderID(orderID)
}

func (useCase *PaymentUseCase) GetPaymentStats() (*domain.PaymentStats, error) {
	return useCase.paymentRepository.GetStats()
}