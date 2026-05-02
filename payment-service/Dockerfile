FROM golang:1.25-alpine AS builder

WORKDIR /app

# Copy the contracts repo first
COPY contracts-repo ./contracts-repo

# Copy service code
COPY payment-service ./payment-service

# Build the app
WORKDIR /app/payment-service
RUN go mod download
RUN go build -o main ./cmd/main.go

# Final stage
FROM alpine:latest
WORKDIR /root/
COPY --from=builder /app/payment-service/main .

EXPOSE 8082 50051

CMD ["./main"]
