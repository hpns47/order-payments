package domain

import "time"

type Order struct {
    ID             string    `json:"id"`
    CustomerID     string    `json:"customer_id"`
    ItemName       string    `json:"item_name"`
    Amount         int64     `json:"amount"`
    Status         string    `json:"status"`
    IdempotencyKey string    `json:"-"` 
    CreatedAt      time.Time `json:"created_at"`
}

type OrderRepository interface {
    Create(order *Order) error
    GetByID(id string) (*Order, error)
    GetByIdempotencyKey(key string) (*Order, error) 
    Update(order *Order) error
    ListByAmountRange(minAmount,maxAmount int64) ([]*Order,error)
}

type PaymentClient interface {
    AuthorizePayment(orderID string, amount int64) (string, error)
}