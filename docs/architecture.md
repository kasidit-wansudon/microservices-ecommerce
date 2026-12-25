# Architecture

## Services and data

Each service owns its database and nobody else reads it: `products_db`, `orders_db`, `payments_db`, `users_db`. The notification service has none. Redis is only used by the gateway, to count requests.

Services create or extend their tables when they start.

## Synchronous calls (gRPC)

The order service calls the product and the payment service, see `proto/`. The generated code is checked in under `internal/pb`, so that each service can be built from its own folder.

Every call that changes something can be repeated safely, because after a timeout nobody knows whether it was carried out:

- `ReserveInventory` and `ReleaseInventory` keep one row per order and product.
- `ProcessPayment` has an idempotency key, stored under a unique index before Stripe is asked. Stripe gets a key as well.
- `RefundPayment` with amount 0 means "everything that is left". Refunds are recorded under a lock, so parallel ones cannot exceed the payment. If the answer of Stripe is late or lost, the refund stays open, and the next request for the same amount or for everything continues it under the same key. Refunds made in the Stripe dashboard are counted when their webhook arrives.

## Events (RabbitMQ)

| Exchange | Key | Sent when | Read by |
|---|---|---|---|
| `order_events` | `order.confirmed` | paid and reserved | notification |
| `order_events` | `order.updated` | shipping, delivered | notification |
| `order_events` | `order.cancelled` | cancelled after it had been accepted | notification |
| `payment_events` | `payment.succeeded`, `payment.failed` | Stripe has decided | notification, order |

The formats are in `contracts/`. Senders wait for the broker's confirmation, but at most two seconds, and after such a wait they leave the broker alone for five. A payment result that was sent is not sent again when Stripe reports it too. The notification service tries a message four times, then moves it to `notification.<key>.dlq`.

## Order status

```
pending ──► confirmed ──► shipping ──► delivered
   │            │
   ├──► payment_processing ──► confirmed
   │            │
   └────────────┴──► cancelled
```

Cancelling is possible until the order ships. It claims the order first, then refunds, then returns the stock.

- If the refund is refused, the order goes back to its previous status.
- If nobody knows whether the refund went through, or the stock could not be returned, the order stays cancelled and the answer is an error. Cancelling again finishes the rest. The same helps after the order service was killed half way.
- If the refund is still uncertain when somebody cancels again, the items stay reserved for the first minute: the first request may be running, and if its refund is refused, the order goes on and needs them.

If the payment event finds an order that is still `pending` after a minute, the order service asks for the payment once more. If the money is there, the order is confirmed; if the saga had already given it back, the order is cancelled.

## Identity

The gateway verifies the access token (HS256, 15 minutes), removes any `X-User-*` header the client sent, and sets `X-User-ID`, `X-User-Role` and `X-User-Email` for the services. Products are written by administrators; orders and payments are shown to their owner and to administrators. The user service checks the token itself.

## Failure handling in the gateway

If a service cannot be reached (502, 503, 504) five times in a row, it is not called for 30 seconds; then a single request tests whether it is back. A 500 does not count, because the service did answer. Bodies above 1 MB are refused with 413. If Redis is down, requests are let through without a limit.
