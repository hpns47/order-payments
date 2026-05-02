package http

import (
	"net/http"
	"payment-service/internal/usecase"

	"github.com/gin-gonic/gin"
)

type PaymentHandler struct {
	useCase *usecase.PaymentUseCase
}

func NewPaymentHandler(useCase *usecase.PaymentUseCase) *PaymentHandler {
	return &PaymentHandler{useCase: useCase}
}

func (handler *PaymentHandler) ProcessPayment(context *gin.Context) {
	var request struct {
		OrderID string `json:"order_id"`
		Amount  int64  `json:"amount"`
	}

	if err := context.ShouldBindJSON(&request); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	payment, err := handler.useCase.ProcessPayment(request.OrderID, request.Amount)
	if err != nil && payment == nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	context.JSON(http.StatusCreated, payment)
}

func (handler *PaymentHandler) GetPaymentStatus(context *gin.Context) {
	orderID := context.Param("order_id")
	payment, err := handler.useCase.GetPaymentByOrder(orderID) 
	if err != nil {
		context.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	context.JSON(http.StatusOK, payment)
}