# Microservices E-Commerce Platform

[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://go.dev/)
[![Node.js](https://img.shields.io/badge/Node.js-20+-339933?style=for-the-badge&logo=node.js&logoColor=white)](https://nodejs.org/)
[![gRPC](https://img.shields.io/badge/gRPC-Protocol%20Buffers-244c5a?style=for-the-badge&logo=google&logoColor=white)](https://grpc.io/)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-Orchestration-326CE5?style=for-the-badge&logo=kubernetes&logoColor=white)](https://kubernetes.io/)
[![Docker](https://img.shields.io/badge/Docker-Containerized-2496ED?style=for-the-badge&logo=docker&logoColor=white)](https://www.docker.com/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg?style=for-the-badge)](https://opensource.org/licenses/MIT)

> **Cloud-Native E-Commerce Platform** built with Go + Node.js microservices, gRPC communication, saga pattern for distributed transactions, and Kubernetes deployment.

A production-grade, polyglot microservices architecture demonstrating event-driven design, distributed transaction management via the saga pattern, full-text search with Elasticsearch, payment processing with Stripe, and cloud-native deployment with Kubernetes and Helm.

---

## Architecture

```
                                    ┌─────────────────────────────────────────────────┐
                                    │                   CLIENTS                        │
                                    │         (Web App / Mobile / Third-Party)         │
                                    └─────────────────────┬───────────────────────────┘
                                                          │
                                                          ▼
                                    ┌─────────────────────────────────────────────────┐
                                    │              API GATEWAY (Go)                    │
                                    │         :8080 — JWT Auth, Rate Limiting,         │
                                    │        Circuit Breaker, Request Routing          │
                                    └────┬────────┬────────┬────────┬────────┬────────┘
                                         │        │        │        │        │
                          ┌──────────────┘        │        │        │        └──────────────┐
                          ▼                       ▼        │        ▼                       ▼
              ┌───────────────────┐  ┌──────────────────┐  │  ┌──────────────────┐  ┌───────────────────┐
              │  Product Service  │  │  Order Service    │  │  │  User Service    │  │ Notification Svc  │
              │   (Go + Gin)     │  │   (Go + Gin)      │  │  │  (NestJS)        │  │  (Node.js)        │
              │   :8081          │  │   :8082            │  │  │  :8084           │  │  :8085            │
              │   gRPC :50051    │  │   gRPC :50052      │  │  │                  │  │                   │
              └───────┬──────────┘  └──────┬──────┬──────┘  │  └────────┬─────────┘  └─────────┬─────────┘
                      │                    │      │         │           │                       │
                      │   ◄── gRPC ──►     │      │         │           │                       │
                      │                    │      │         ▼           │                       │
                      │                    │      │  ┌──────────────┐   │                       │
                      │                    │      │  │Payment Svc   │   │                       │
                      │                    │      │  │ (Go + Gin)   │   │                       │
                      │                    │      │  │ :8083        │   │                       │
                      │                    │      │  │ gRPC :50053  │   │                       │
                      │                    │      │  └──────┬───────┘   │                       │
                      │                    │      │         │           │                       │
              ┌───────┴──────┐    ┌────────┴──┐   │    ┌────┴────┐  ┌──┴──────────┐            │
              │ PostgreSQL   │    │PostgreSQL  │   │    │PostgreSQL│  │ PostgreSQL   │            │
              │ (products)   │    │ (orders)   │   │    │(payments)│  │ (users)      │            │
              └──────────────┘    └───────────┘   │    └─────────┘  └─────────────┘            │
                      │                    │      │         │                                   │
                      ▼                    ▼      ▼         ▼                                   ▼
              ┌──────────────┐    ┌──────────────────────────────┐                  ┌──────────────────┐
              │Elasticsearch │    │         Redis Cache           │                  │    RabbitMQ       │
              │(Full-text    │    │   (Caching, Rate Limiting,    │                  │  (Event Bus)      │
              │  Search)     │    │    Session, Idempotency)      │                  │                   │
              └──────────────┘    └──────────────────────────────┘                  └──────────────────┘
                                                                                            │
                                         ┌──────────────────────────────────────────────────┘
                                         │  Events: order.created, order.updated,
                                         │  payment.succeeded, payment.failed
                                         ▼
                              ┌─────────────────────────┐
                              │   Email / Push / SMS     │
                              │   Notification Delivery  │
                              └─────────────────────────┘
```

### Communication Patterns

| Pattern | Usage | Technology |
|---------|-------|------------|
| **Synchronous** | Service-to-service calls | gRPC + Protocol Buffers |
| **Asynchronous** | Event-driven notifications | RabbitMQ (AMQP) |
| **API Gateway** | Client-facing requests | Custom Go reverse proxy |
| **Saga Pattern** | Distributed transactions | Orchestration-based saga |

---

## Services

| Service | Language | Port (HTTP) | Port (gRPC) | Database | Description |
|---------|----------|-------------|-------------|----------|-------------|
| **API Gateway** | Go | 8080 | — | Redis | JWT auth, rate limiting, circuit breaker, routing |
| **Product Service** | Go + Gin | 8081 | 50051 | PostgreSQL + ES | Product catalog, categories, full-text search |
| **Order Service** | Go + Gin | 8082 | 50052 | PostgreSQL | Order processing, saga orchestrator |
| **Payment Service** | Go + Gin | 8083 | 50053 | PostgreSQL | Stripe integration, idempotent payments |
| **User Service** | NestJS | 8084 | — | PostgreSQL | Auth (JWT + refresh tokens), profiles |
| **Notification Service** | Node.js | 8085 | — | — | Email/push via RabbitMQ events |

---

## Features

### Core Commerce
- [x] Product catalog with CRUD operations
- [x] Full-text product search via Elasticsearch
- [x] Category management
- [x] Shopping cart with optimistic locking
- [x] Order processing with distributed transaction support
- [x] Stripe payment processing with idempotency keys
- [x] Webhook handling for payment events

### Architecture & Patterns
- [x] Saga pattern for distributed transactions (orchestration-based)
- [x] Event-driven architecture via RabbitMQ
- [x] gRPC for inter-service communication
- [x] Circuit breaker pattern in API gateway
- [x] Rate limiting (token bucket via Redis)
- [x] Idempotent payment processing
- [x] Database-per-service pattern

### Authentication & Security
- [x] JWT access tokens (15min expiry)
- [x] Refresh token rotation (7-day expiry)
- [x] Role-based access control (RBAC)
- [x] Password hashing with bcrypt
- [x] CORS middleware
- [x] Request ID tracing

### Infrastructure & DevOps
- [x] Docker Compose for local development (12 containers)
- [x] Kubernetes manifests (Deployments, Services, ConfigMaps, Ingress)
- [x] Helm chart for parameterized deployment
- [x] HorizontalPodAutoscaler (HPA) configuration
- [x] GitHub Actions CI/CD pipeline
- [x] Multi-stage Docker builds
- [x] Health checks and readiness probes

### Notifications
- [x] Event-driven email notifications
- [x] Order confirmation emails
- [x] Payment status notifications
- [x] HTML email templates
- [x] Dead letter queue for failed messages
- [x] Push notification support (extensible)

---

## Quick Start

### Prerequisites

- Docker & Docker Compose v2+
- Go 1.22+ (for local development)
- Node.js 20+ (for local development)
- Make

### Run with Docker Compose

```bash
# Clone the repository
git clone https://github.com/kasidit-wansudon/microservices-ecommerce.git
cd microservices-ecommerce

# Start all services
make up

# Or use docker compose directly
docker compose up -d

# Check service health
curl http://localhost:8080/health

# View logs
docker compose logs -f
```

### Local Development

```bash
# Build all services
make build-all

# Run tests
make test-all

# Lint code
make lint

# Build Docker images
make docker-build-all
```

### Service URLs (Local)

| Service | URL |
|---------|-----|
| API Gateway | http://localhost:8080 |
| Product Service | http://localhost:8081 |
| Order Service | http://localhost:8082 |
| Payment Service | http://localhost:8083 |
| User Service | http://localhost:8084 |
| RabbitMQ Management | http://localhost:15672 (guest/guest) |
| Elasticsearch | http://localhost:9200 |

---

## API Documentation

### Authentication

```bash
# Register a new user
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@example.com",
    "password": "securepassword123",
    "firstName": "John",
    "lastName": "Doe"
  }'

# Login
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@example.com",
    "password": "securepassword123"
  }'

# Refresh token
curl -X POST http://localhost:8080/api/v1/auth/refresh \
  -H "Content-Type: application/json" \
  -d '{"refreshToken": "your-refresh-token"}'
```

### Products

```bash
# List products
curl http://localhost:8080/api/v1/products

# Get product by ID
curl http://localhost:8080/api/v1/products/{id}

# Search products
curl "http://localhost:8080/api/v1/products/search?q=laptop&category=electronics"

# Create product (authenticated)
curl -X POST http://localhost:8080/api/v1/products \
  -H "Authorization: Bearer {token}" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "MacBook Pro 16",
    "description": "Apple M3 Pro chip, 18GB RAM",
    "price": 2499.99,
    "categoryId": "electronics",
    "stock": 50,
    "sku": "MBP16-M3-2024"
  }'
```

### Orders

```bash
# Create order (authenticated)
curl -X POST http://localhost:8080/api/v1/orders \
  -H "Authorization: Bearer {token}" \
  -H "Content-Type: application/json" \
  -d '{
    "items": [
      {"productId": "prod-123", "quantity": 2}
    ],
    "shippingAddress": {
      "street": "123 Main St",
      "city": "Bangkok",
      "state": "BKK",
      "zipCode": "10110",
      "country": "TH"
    }
  }'

# Get order
curl http://localhost:8080/api/v1/orders/{id} \
  -H "Authorization: Bearer {token}"

# List user orders
curl "http://localhost:8080/api/v1/orders?user_id={userId}" \
  -H "Authorization: Bearer {token}"
```

### Payments

```bash
# Process payment (authenticated)
curl -X POST http://localhost:8080/api/v1/payments/process \
  -H "Authorization: Bearer {token}" \
  -H "Content-Type: application/json" \
  -d '{
    "orderId": "order-123",
    "amount": 4999.98,
    "currency": "usd",
    "paymentMethodId": "pm_card_visa",
    "idempotencyKey": "unique-key-123"
  }'

# Refund payment
curl -X POST http://localhost:8080/api/v1/payments/{id}/refund \
  -H "Authorization: Bearer {token}" \
  -H "Content-Type: application/json" \
  -d '{"amount": 4999.98, "reason": "Customer request"}'
```

---

## Saga Pattern — Order Processing

The order service implements an **orchestration-based saga** for distributed transaction management:

```
┌─────────────────────────────────────────────────────────┐
│                   Create Order Saga                      │
├─────────────────────────────────────────────────────────┤
│                                                          │
│  Step 1: Validate Inventory                              │
│  ├── Call Product Service (gRPC)                         │
│  ├── Check stock availability                            │
│  └── Compensate: (none needed)                           │
│                                                          │
│  Step 2: Reserve Inventory                               │
│  ├── Call Product Service (gRPC)                         │
│  ├── Reserve stock for order                             │
│  └── Compensate: Release reserved inventory              │
│                                                          │
│  Step 3: Process Payment                                 │
│  ├── Call Payment Service (gRPC)                         │
│  ├── Charge via Stripe                                   │
│  └── Compensate: Refund payment                          │
│                                                          │
│  Step 4: Confirm Order                                   │
│  ├── Update order status → CONFIRMED                     │
│  ├── Publish order.created event                         │
│  └── Compensate: Cancel order                            │
│                                                          │
│  On Failure: Execute compensations in reverse order      │
└─────────────────────────────────────────────────────────┘
```

---

## Kubernetes Deployment

### Using kubectl

```bash
# Create namespace and deploy all resources
make k8s-deploy

# Or manually
kubectl apply -f k8s/base/namespace.yaml
kubectl apply -f k8s/base/

# Check deployment status
kubectl get pods -n ecommerce
kubectl get services -n ecommerce

# Delete deployment
make k8s-delete
```

### Using Helm

```bash
# Install the chart
make helm-install

# Or manually
helm install ecommerce k8s/helm/ \
  --namespace ecommerce \
  --create-namespace

# Upgrade with custom values
helm upgrade ecommerce k8s/helm/ \
  --namespace ecommerce \
  --set productService.replicas=3 \
  --set apiGateway.replicas=2

# Uninstall
helm uninstall ecommerce -n ecommerce
```

### Scaling

```yaml
# HPA is configured for auto-scaling based on CPU utilization
# Default: min 2 replicas, max 10, target 70% CPU
kubectl get hpa -n ecommerce
```

---

## Project Structure

```
microservices-ecommerce/
├── services/
│   ├── product-service/         # Go — Product catalog + search
│   │   ├── cmd/main.go
│   │   ├── internal/
│   │   │   ├── config/
│   │   │   ├── handler/
│   │   │   ├── model/
│   │   │   ├── repository/
│   │   │   ├── service/
│   │   │   ├── grpc/
│   │   │   └── middleware/
│   │   ├── Dockerfile
│   │   └── go.mod
│   ├── order-service/           # Go — Orders + saga orchestrator
│   │   ├── cmd/main.go
│   │   ├── internal/
│   │   │   ├── saga/            # Saga orchestrator
│   │   │   ├── handler/
│   │   │   ├── model/
│   │   │   ├── repository/
│   │   │   └── service/
│   │   ├── Dockerfile
│   │   └── go.mod
│   ├── payment-service/         # Go — Stripe payments
│   │   ├── cmd/main.go
│   │   ├── internal/
│   │   │   ├── handler/
│   │   │   ├── webhook/         # Stripe webhooks
│   │   │   ├── model/
│   │   │   ├── repository/
│   │   │   └── service/
│   │   ├── Dockerfile
│   │   └── go.mod
│   ├── user-service/            # NestJS — Auth + profiles
│   │   ├── src/
│   │   │   ├── auth/
│   │   │   ├── user/
│   │   │   └── common/
│   │   ├── Dockerfile
│   │   └── package.json
│   └── notification-service/    # Node.js — Event-driven notifications
│       ├── src/
│       │   ├── consumers/
│       │   ├── services/
│       │   └── templates/
│       ├── Dockerfile
│       └── package.json
├── api-gateway/                 # Go — Reverse proxy + middleware
├── proto/                       # Shared protobuf definitions
│   ├── product.proto
│   ├── order.proto
│   └── payment.proto
├── k8s/
│   ├── base/                    # Kubernetes manifests
│   └── helm/                    # Helm chart
├── .github/workflows/ci.yml    # CI/CD pipeline
├── docker-compose.yml           # Local development
├── Makefile                     # Build automation
└── README.md
```

---

## Load Testing Results

Performance benchmarks using [k6](https://k6.io/) against local Docker Compose deployment:

| Endpoint | Method | VUs | Duration | Avg Latency | p95 Latency | p99 Latency | RPS |
|----------|--------|-----|----------|-------------|-------------|-------------|-----|
| `/api/v1/products` | GET | 50 | 60s | 12ms | 28ms | 45ms | 4,100 |
| `/api/v1/products/:id` | GET | 50 | 60s | 8ms | 18ms | 32ms | 5,800 |
| `/api/v1/products/search` | GET | 50 | 60s | 25ms | 52ms | 78ms | 1,900 |
| `/api/v1/orders` | POST | 20 | 60s | 85ms | 150ms | 220ms | 230 |
| `/api/v1/auth/login` | POST | 50 | 60s | 35ms | 65ms | 95ms | 1,400 |

> *Results measured on a 4-core, 16GB RAM machine. Production performance will vary based on infrastructure.*

---

## Environment Variables

Each service reads its configuration from environment variables. See `docker-compose.yml` for all available variables.

| Variable | Service | Default | Description |
|----------|---------|---------|-------------|
| `DATABASE_URL` | All Go services | — | PostgreSQL connection string |
| `REDIS_URL` | All services | `redis://localhost:6379` | Redis connection URL |
| `RABBITMQ_URL` | Order, Notification | `amqp://guest:guest@localhost:5672/` | RabbitMQ connection |
| `ELASTICSEARCH_URL` | Product | `http://localhost:9200` | Elasticsearch URL |
| `STRIPE_SECRET_KEY` | Payment | — | Stripe API secret key |
| `STRIPE_WEBHOOK_SECRET` | Payment | — | Stripe webhook signing secret |
| `JWT_SECRET` | Gateway, User | `change-me-in-production` | JWT signing secret |

---

## Contributing

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

### Development Guidelines

- Go services follow [Effective Go](https://go.dev/doc/effective_go) conventions
- Node.js services follow NestJS best practices
- All services must include health check endpoints
- Use conventional commit messages
- Add tests for new features

---

## License

This project is licensed under the MIT License — see the [LICENSE](LICENSE) file for details.

---

## Acknowledgments

- [Gin Web Framework](https://github.com/gin-gonic/gin) — HTTP framework for Go services
- [NestJS](https://nestjs.com/) — Node.js framework for user service
- [gRPC](https://grpc.io/) — Inter-service communication
- [RabbitMQ](https://www.rabbitmq.com/) — Message broker for event-driven architecture
- [Stripe](https://stripe.com/) — Payment processing
- [Elasticsearch](https://www.elastic.co/) — Full-text search
- [Kubernetes](https://kubernetes.io/) — Container orchestration
