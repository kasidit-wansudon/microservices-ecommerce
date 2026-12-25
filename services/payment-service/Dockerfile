# Build stage
FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /payment-service ./cmd/main.go

# Runtime stage
FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata

RUN adduser -D -g '' appuser
USER appuser

WORKDIR /app

COPY --from=builder /payment-service .

EXPOSE 8083
EXPOSE 50053

CMD ["./payment-service"]
