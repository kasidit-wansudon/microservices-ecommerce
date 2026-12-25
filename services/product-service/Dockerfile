FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /app

# Copy go module files first for better caching
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/product-service ./cmd/main.go

# Runtime stage
FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata

RUN adduser -D -g '' appuser
USER appuser

WORKDIR /app

COPY --from=builder /app/product-service .

# Expose HTTP and gRPC ports
EXPOSE 8081
EXPOSE 50051

# Run the service
CMD ["./product-service"]
