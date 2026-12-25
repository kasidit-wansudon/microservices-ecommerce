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
- `GET /api/v1/categories`
- `POST /api/v1/webhooks/stripe` (checked by its signature)
- `GET /health`

"admin" below means that the token has to belong to an administrator. The first one is created from `ADMIN_EMAIL` and `ADMIN_PASSWORD`.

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
| POST | `/api/v1/products` | Create product (admin) |
| PUT | `/api/v1/products/:id` | Update product (admin) |
| DELETE | `/api/v1/products/:id` | Delete product (admin) |
| GET | `/api/v1/products/search` | Search name, description and SKU, `?q=` |
| GET | `/api/v1/categories` | List categories |
| POST | `/api/v1/categories` | Create category (admin) |

### Orders
| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/orders` | Create order (triggers saga) |
| GET | `/api/v1/orders/:id` | Get an own order |
| GET | `/api/v1/orders` | List own orders; admin: `?user_id=` for somebody else |
| PUT | `/api/v1/orders/:id/status` | Set `shipping` or `delivered` (admin) |
| POST | `/api/v1/orders/:id/cancel` | Cancel an own order that was not shipped: refund and return to stock. Can be repeated |

### Payments
| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/payments/process` | Charge by hand (admin); customers pay by creating an order |
| GET | `/api/v1/payments/:id` | Get an own payment |
| GET | `/api/v1/payments/order/:order_id` | Get the payment of an own order |
| POST | `/api/v1/payments/:id/refund` | Refund (admin), amount 0 = everything that is left |
| POST | `/api/v1/webhooks/stripe` | Stripe webhook endpoint |

### Creating an order

```bash
curl -X POST http://localhost:8080/api/v1/orders \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{
    "items": [{"product_id": "<id>", "quantity": 2}],
    "customer_name": "Ana",
    "shipping_address": {"street": "1 Main St", "city": "Bangkok", "zip_code": "10110", "country": "TH"},
    "payment_method_id": "pm_card_visa"
  }'
```

With `payment_method_id` the payment is confirmed at once. Without it the answer has the status `payment_processing` and a `payment_client_secret`, with which the browser finishes the payment through Stripe.js.

### Amounts

Products and orders use dollars (`12.50`), payments use cents (`1250`).

## Errors

The products, orders, payments and the gateway answer with

```json
{"error": "what went wrong"}
```

A refused order (`409`: not enough stock, card declined) also contains the cancelled `order`. The user service uses the format of NestJS: `{"statusCode": 400, "message": ["..."], "error": "Bad Request"}`.

If cancelling answers `500` with "the order is cancelled, but ...", the refund or the return to stock is not certain yet. Send the request again.

## Pagination

The product list and search take `page` (default 1, at most 1000000), `page_size` (default 20, at most 100), `sort` (`name`, `price`, `stock`, `created_at`, `updated_at`) and `order` (`asc`, `desc`), and answer with

```json
{"products": [], "total": 150, "page": 1, "page_size": 20, "total_pages": 8}
```
