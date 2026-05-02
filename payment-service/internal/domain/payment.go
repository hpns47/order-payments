package domain

import "time"

type Payment struct {
    ID            string    `json:"id"`
    OrderID       string    `json:"order_id"`
    TransactionID string    `json:"transaction_id"` 
    Amount        int64     `json:"amount"`
    Status        string    `json:"status"`
    CreatedAt     time.Time `json:"created_at"`
}

type PaymentStats struct {
    TotalCount      int64
    AuthorizedCount int64
    DeclinedCount   int64
    TotalAmount     int64
}

type PaymentRepository interface {
    Save(payment *Payment) error
    GetByOrderID(orderID string) (*Payment, error)
    GetStats() (*PaymentStats, error)
}