# Architecture

## Services and data

Each service owns its database and nobody else reads it: `products_db`, `orders_db`, `payments_db`, `users_db`. The notification service has none. Redis is only used by the gateway, to count requests.

Services create or extend their tables when they start.

## Synchronous calls (gRPC)

The order service calls the product and the payment service, see `proto/`. The generated code is checked in under `internal/pb`, so that each service can be built from its own folder.

Every call that changes something can be repeated safely, because after a timeout nobody knows whether it was carried out:

- `ReserveInventory` and `ReleaseInventory` keep one row per order and product.
- `ProcessPayment` has an idempotency key, stored under a unique index before Stripe is asked. Stripe gets a key as well.
- `RefundPayment` with amount 0 means "everything that is left". Refunds are recorded under a lock, so parallel ones cannot exceed the payment.

## Events (RabbitMQ)

| Exchange | Key | Sent when | Read by |
|---|---|---|---|
| `order_events` | `order.confirmed` | paid and reserved | notification |
| `order_events` | `order.updated` | shipping, delivered | notification |
| `order_events` | `order.cancelled` | cancelled after it had been accepted | notification |
| `payment_events` | `payment.succeeded`, `payment.failed` | Stripe has decided | notification, order |

The formats are in `contracts/`. Senders wait for the broker's confirmation. The notification service tries a message four times, then moves it to `notification.<key>.dlq`.

## Order status

```
pending ──► confirmed ──► shipping ──► delivered
   │            │
   ├──► payment_processing ──► confirmed
   │            │
   └────────────┴──► cancelled
```

Cancelling is possible until the order ships. It claims the order first, then refunds, then returns the stock. If the refund fails, the order goes back to its previous status and the request can be repeated.

## Identity

The gateway verifies the access token (HS256, 15 minutes), removes any `X-User-*` header the client sent, and sets `X-User-ID`, `X-User-Role` and `X-User-Email` for the services. Products are written by administrators; orders and payments are shown to their owner and to administrators. The user service checks the token itself.

## Failure handling in the gateway

After five errors in a row a service is not called for 30 seconds; then a single request tests whether it is back. If Redis is down, requests are let through without a limit.
