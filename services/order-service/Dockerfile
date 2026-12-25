FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /order-service ./cmd/main.go

# ---

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata

RUN adduser -D -g '' appuser
USER appuser

WORKDIR /app

COPY --from=builder /order-service .

EXPOSE 8082
EXPOSE 50052

CMD ["./order-service"]
