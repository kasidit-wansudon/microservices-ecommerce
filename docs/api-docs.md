# API Documentation

## Base URL
- Local: `http://localhost:8080`
- All requests go through the API Gateway

## Authentication
Most endpoints require a JWT token in the Authorization header:
```
Authorization: Bearer <access_token>
```

Public endpoints (no auth required):
- `POST /api/v1/auth/register`
- `POST /api/v1/auth/login`
- `POST /api/v1/auth/refresh`
- `GET /api/v1/products`
- `GET /api/v1/products/:id`
- `GET /api/v1/products/search`
- `GET /health`

## Endpoints

### Auth
| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/auth/register` | Register new user |
| POST | `/api/v1/auth/login` | Login, returns JWT + refresh token |
| POST | `/api/v1/auth/refresh` | Refresh access token |

### Users
| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/users/profile` | Get current user profile |
| PUT | `/api/v1/users/profile` | Update current user profile |
| GET | `/api/v1/users/:id` | Get user by ID (admin) |

### Products
| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/products` | List products (paginated) |
| GET | `/api/v1/products/:id` | Get product by ID |
| POST | `/api/v1/products` | Create product |
| PUT | `/api/v1/products/:id` | Update product |
| DELETE | `/api/v1/products/:id` | Delete product |
| GET | `/api/v1/products/search` | Full-text search |
| GET | `/api/v1/categories` | List categories |
| POST | `/api/v1/categories` | Create category |

### Orders
| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/orders` | Create order (triggers saga) |
| GET | `/api/v1/orders/:id` | Get order by ID |
| GET | `/api/v1/orders` | List orders (by user_id) |
| PUT | `/api/v1/orders/:id/status` | Update order status |
| POST | `/api/v1/orders/:id/cancel` | Cancel order |

### Payments
| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/payments/process` | Process payment |
| GET | `/api/v1/payments/:id` | Get payment details |
| GET | `/api/v1/payments/order/:order_id` | Get payment by order |
| POST | `/api/v1/payments/:id/refund` | Refund payment |
| POST | `/api/v1/webhooks/stripe` | Stripe webhook endpoint |

## Error Responses

All errors follow a consistent format:
```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Invalid request body",
    "details": [
      {"field": "email", "message": "must be a valid email"}
    ]
  }
}
```

## Pagination

List endpoints support pagination via query parameters:
- `page` (default: 1)
- `page_size` (default: 20, max: 100)

Response includes:
```json
{
  "data": [...],
  "total": 150,
  "page": 1,
  "pageSize": 20
}
```
