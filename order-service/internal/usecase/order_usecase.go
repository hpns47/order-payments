package usecase

import (
	"errors"
	"order-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

type OrderUseCase struct {
	orderRepository          domain.OrderRepository
	paymentClient domain.PaymentClient
}

func NewOrderUseCase(repository domain.OrderRepository, client domain.PaymentClient) *OrderUseCase {
	return &OrderUseCase{orderRepository: repository, paymentClient: client}
}

func (useCase *OrderUseCase) CreateOrder(customerID, itemName string, amount int64, idempotencyKey string) (*domain.Order, error) {
	if amount <= 0 {
		return nil, errors.New("amount must be greater than zero")
	}

	if idempotencyKey != "" {
        existing, err := useCase.orderRepository.GetByIdempotencyKey(idempotencyKey)
        if err == nil && existing != nil {
            return existing, nil 
        }
    }

	order := &domain.Order{
		ID:         uuid.New().String(),
		CustomerID: customerID,
		ItemName:   itemName,
		Amount:     amount,
		Status:     "Pending",
		IdempotencyKey: idempotencyKey,
		CreatedAt:  time.Now(),
	}

	if err := useCase.orderRepository.Create(order); err != nil {
		return nil, err
	}

	transactionID, err := useCase.paymentClient.AuthorizePayment(order.ID, order.Amount)
	if err != nil {
		order.Status = "Failed"
		useCase.orderRepository.Update(order)
		return order, err
	}

	if transactionID != "" {
		order.Status = "Paid"
	} else {
		order.Status = "Failed"
	}

	useCase.orderRepository.Update(order)
	return order, nil
}

func (useCase *OrderUseCase) GetOrder(id string) (*domain.Order, error) {
	return useCase.orderRepository.GetByID(id)
}

func (useCase *OrderUseCase) CancelOrder(id string) error {
	order, err := useCase.orderRepository.GetByID(id)
	if err != nil {
		return err
	}
	if order.Status != "Pending" {
		return errors.New("only pending orders can be cancelled")
	}
	order.Status = "Cancelled"
	return useCase.orderRepository.Update(order)
}

func (useCase *OrderUseCase) ListOrdersByAmountRange(minAmount,maxAmount int64) ([]*domain.Order,error){
	if minAmount <= 0 {
		return nil, errors.New("min amount must be >  0")
	}
	if maxAmount <= 0 {
		return nil, errors.New("max amount must be >  0")
	}
	if maxAmount > 1000000 {
		return nil, errors.New("max amount must be less than 1000000")
	}
	if minAmount > maxAmount {
		return nil, errors.New("min amount must be less than max amount")
	}
	return useCase.orderRepository.ListByAmountRange(minAmount,maxAmount)
}