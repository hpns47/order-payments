FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY notification-service ./notification-service

WORKDIR /app/notification-service
RUN go mod download
RUN go build -o main ./cmd/main.go

FROM alpine:latest
WORKDIR /root/
COPY --from=builder /app/notification-service/main .

CMD ["./main"]
