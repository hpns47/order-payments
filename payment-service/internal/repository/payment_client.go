package repository

import (
	"database/sql"
	"errors"
	"payment-service/internal/domain"
)

type PostgresPaymentRepository struct {
	database *sql.DB
}

func NewPostgresPaymentRepository(db *sql.DB) *PostgresPaymentRepository {
	return &PostgresPaymentRepository{database: db}
}

func (repository *PostgresPaymentRepository) Save(payment *domain.Payment) error {
	query := `INSERT INTO payments (id, order_id, transaction_id, amount, status, created_at) 
              VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := repository.database.Exec(query, payment.ID, payment.OrderID, payment.TransactionID, payment.Amount, payment.Status, payment.CreatedAt)
	return err
}

func (repository *PostgresPaymentRepository) GetByOrderID(orderID string) (*domain.Payment, error) {
	query := `SELECT id, order_id, transaction_id, amount, status, created_at FROM payments WHERE order_id = $1`
	row := repository.database.QueryRow(query, orderID)

	var payment domain.Payment
	err := row.Scan(&payment.ID, &payment.OrderID, &payment.TransactionID, &payment.Amount, &payment.Status, &payment.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("payment not found")
		}
		return nil, err
	}
	return &payment, nil
}

func (repository *PostgresPaymentRepository) GetStats() (*domain.PaymentStats, error) {
	query := `
		SELECT
			COUNT(*) AS total_count,
			COUNT(*) FILTER (WHERE status = 'Authorized') AS authorized_count,
			COUNT(*) FILTER (WHERE status = 'Declined') AS declined_count,
			COALESCE(SUM(amount), 0) AS total_amount
		FROM payments`
	row := repository.database.QueryRow(query)

	var stats domain.PaymentStats
	err := row.Scan(&stats.TotalCount, &stats.AuthorizedCount, &stats.DeclinedCount, &stats.TotalAmount)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}