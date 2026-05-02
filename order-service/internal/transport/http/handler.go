package http

import (
	"net/http"
	"order-service/internal/usecase"
	"strconv"

	"github.com/gin-gonic/gin"
)

type OrderHandler struct {
	useCase *usecase.OrderUseCase
}

func NewOrderHandler(useCase *usecase.OrderUseCase) *OrderHandler {
	return &OrderHandler{useCase: useCase}
}

func (handler *OrderHandler) CreateOrder(context *gin.Context) {
	idempotencyKey := context.GetHeader("X-Idempotency-Key")
	var request struct {
		CustomerID string `json:"customer_id"`
		ItemName   string `json:"item_name"`
		Amount     int64  `json:"amount"`
	}
	if err := context.ShouldBindJSON(&request); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	order, err := handler.useCase.CreateOrder(request.CustomerID, request.ItemName, request.Amount, idempotencyKey)
	if err != nil {
		if err.Error() == "payment service unavailable" {
			context.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
			return
		}
		context.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	context.JSON(http.StatusCreated, order)
}

func (handler *OrderHandler) GetOrder(context *gin.Context) {
	id := context.Param("id")
	order, err := handler.useCase.GetOrder(id)
	if err != nil {
		context.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}
	context.JSON(http.StatusOK, order)
}

func (handler *OrderHandler) CancelOrder(context *gin.Context) {
	id := context.Param("id")
	err := handler.useCase.CancelOrder(id)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"status": "cancelled"})
}

func (handler *OrderHandler) ListOrdersByAmountRange(context *gin.Context) {
	minAmountRaw := context.Query("min_amount")
	maxAmountRaw := context.Query("max_amount")
	if minAmountRaw == "" || maxAmountRaw == "" {
		context.JSON(http.StatusBadRequest, gin.H{"error": "min_amount and max_amount are required"})
		return
	}
	minAmount, err := strconv.ParseInt(minAmountRaw, 10, 64)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": "min_amount must be a valid integer"})
		return
	}

	maxAmount, err := strconv.ParseInt(maxAmountRaw, 10, 64)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": "max_amount must be a valid integer"})
		return
	}

	orders, err := handler.useCase.ListOrdersByAmountRange(minAmount, maxAmount)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	context.JSON(http.StatusOK, orders)
}