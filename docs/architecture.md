# Architecture Documentation

## Overview

This platform follows a **microservices architecture** with the following key design decisions:

### Database per Service
Each service owns its data store, ensuring loose coupling and independent deployment:
- Product Service → PostgreSQL (products_db) + Elasticsearch
- Order Service → PostgreSQL (orders_db)
- Payment Service → PostgreSQL (payments_db)
- User Service → PostgreSQL (users_db)

### Communication Patterns

#### Synchronous (gRPC)
Used for request/response interactions where the caller needs an immediate response:
- Order Service → Product Service (inventory checks)
- Order Service → Payment Service (payment processing)

#### Asynchronous (RabbitMQ)
Used for event-driven workflows where eventual consistency is acceptable:
- Order events → Notification Service
- Payment events → Notification Service

### Saga Pattern
The Order Service implements an orchestration-based saga for the order creation workflow. This ensures data consistency across services without distributed transactions (2PC).

### API Gateway
A custom Go reverse proxy handles:
- Request routing to appropriate services
- JWT authentication
- Rate limiting via Redis
- Circuit breaker for fault tolerance

## Deployment

### Local Development
Docker Compose runs all 12 containers with proper dependency ordering and health checks.

### Production (Kubernetes)
Helm charts provide parameterized deployment with:
- HorizontalPodAutoscaler for auto-scaling
- Resource limits and requests
- Liveness and readiness probes
- Ingress for external traffic routing
