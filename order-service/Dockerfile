FROM golang:1.25-alpine AS builder

WORKDIR /app

# Copy the contracts repo first
COPY contracts-repo ./contracts-repo

# Copy service code
COPY order-service ./order-service

# Build the app
WORKDIR /app/order-service
RUN go mod download
RUN go build -o main ./cmd/main.go

# Final stage
FROM alpine:latest
WORKDIR /root/
COPY --from=builder /app/order-service/main .

EXPOSE 8081 50052

CMD ["./main"]
