package repository

import (
	"database/sql"
	"errors"
	"order-service/internal/domain"
)

type PostgresOrderRepository struct {
	database *sql.DB
}

func NewPostgresOrderRepository(db *sql.DB) *PostgresOrderRepository {
	return &PostgresOrderRepository{database: db}
}

func (repository *PostgresOrderRepository) Create(order *domain.Order) error {
	query := `INSERT INTO orders (id, customer_id, item_name, amount, status, created_at, idempotency_key) 
              VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err := repository.database.Exec(query, order.ID, order.CustomerID, order.ItemName, order.Amount, order.Status, order.CreatedAt, order.IdempotencyKey)
	return err
}

func (repository *PostgresOrderRepository) GetByID(orderID string) (*domain.Order, error) {
	query := `SELECT id, customer_id, item_name, amount, status, created_at FROM orders WHERE id = $1`
	row := repository.database.QueryRow(query, orderID)

	var order domain.Order
	err := row.Scan(&order.ID, &order.CustomerID, &order.ItemName, &order.Amount, &order.Status, &order.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("order not found")
		}
		return nil, err
	}
	return &order, nil
}

func (repository *PostgresOrderRepository) Update(order *domain.Order) error {
	query := `UPDATE orders SET status = $1 WHERE id = $2`
	_, err := repository.database.Exec(query, order.Status, order.ID)
	return err
}

func (r *PostgresOrderRepository) GetByIdempotencyKey(key string) (*domain.Order, error) {
    query := `SELECT id, customer_id, item_name, amount, status, created_at FROM orders WHERE idempotency_key = $1`
    var o domain.Order
    err := r.database.QueryRow(query, key).Scan(&o.ID, &o.CustomerID, &o.ItemName, &o.Amount, &o.Status, &o.CreatedAt)
    if err != nil {
        return nil, err
    }
    return &o, nil
}

func (r *PostgresOrderRepository) ListByAmountRange(minAmount,maxAmount int64) ([]*domain.Order,error){
	query := `SELECT id, customer_id, item_name, amount, status, created_at 
	FROM orders 
	WHERE amount >= $1 AND amount <= $2
	ORDER BY created_at DESC`

	rows,err := r.database.Query(query,minAmount,maxAmount)

	if err != nil {
		return nil,err
	}

	defer rows.Close()
	var orders []*domain.Order
	for rows.Next() {
		var order domain.Order
		err := rows.Scan(&order.ID, 
			&order.CustomerID, 
			&order.ItemName, 
			&order.Amount, 
			&order.Status, 
			&order.CreatedAt)
		if err != nil {
			return nil,err
		}
		orders = append(orders,&order)
	}

	if err:= rows.Err();err != nil {
		return nil,err
	}

	return orders, nil
}