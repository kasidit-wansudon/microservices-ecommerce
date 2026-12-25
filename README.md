# Microservices E-Commerce Platform

A shop backend made of six small services: Go (gateway, products, orders, payments) and TypeScript (users, notifications). It shows how an order can span several services and still end in a clean state: an orchestrated **saga** over gRPC, compensation when a step fails, idempotent payments, and events over RabbitMQ.

**State:** a portfolio project, started in March 2026. It has never run a real shop, and there is no user interface.

```
client ──► API gateway :8080 ──► product service ──► PostgreSQL
           JWT, rate limit,  ├─► order service ────► PostgreSQL
           circuit breaker   │     │ gRPC: reserve stock, charge, undo
                             │     ├──► product service
                             │     └──► payment service ──► Stripe
                             ├─► payment service ──► PostgreSQL
                             └─► user service ─────► PostgreSQL

order + payment service ──► RabbitMQ ──► notification service ──► e-mail
                                └──────► order service (payment finished later)
```

| Service | Built with | HTTP | gRPC | What it does |
|---|---|---|---|---|
| `api-gateway` | Go, Gin | 8080 | – | checks the JWT, limits requests per client (Redis), stops calling a broken service, passes the caller's identity on |
| `product-service` | Go, Gin | 8081 | 9081 | catalogue, search, stock reservations |
| `order-service` | Go, Gin | 8082 | 9082 | orders and the saga |
| `payment-service` | Go, Gin | 8083 | 9083 | Stripe payments, refunds, webhooks |
| `user-service` | NestJS | 8084 | – | accounts, login, access and refresh tokens |
| `notification-service` | Node.js | 8085 | – | e-mails from events, retries and dead letter queues |

## Run it

You need Docker with Compose.

```bash
cp .env.example .env     # fill in the two JWT secrets and ADMIN_PASSWORD
make up                  # builds and starts everything
ADMIN_EMAIL=admin@example.com ADMIN_PASSWORD=<yours> scripts/smoke.sh
make down                # stops it, the databases are kept
```

`scripts/smoke.sh` (needs `curl` and `jq`) registers users, creates a product, buys it, cancels the order, and checks prices, stock, refund and access rights on the way. The RabbitMQ management page is at http://localhost:15672 (guest/guest).

`.env.example` switches `PAYMENT_SIMULATION` on: every payment succeeds, no money moves, and the payment method `pm_card_declined` is refused. For Stripe set it to `false` and fill in `STRIPE_SECRET_KEY` and `STRIPE_WEBHOOK_SECRET`; the webhook address is `/api/v1/webhooks/stripe`. Without SMTP user and password, e-mails are only written to the log.

All endpoints are in [docs/api-docs.md](docs/api-docs.md), the reasoning is in [docs/architecture.md](docs/architecture.md).

## How an order works

1. Name and price of every item are read from the catalogue. The client only sends product and quantity.
2. Stock is reserved for all items or for none.
3. The payment service charges once per order, however often it is asked.
4. The order becomes `confirmed`. If the customer still has to confirm the payment in the browser, it becomes `payment_processing` and the Stripe webhook finishes it later.

If a step fails, the earlier ones are undone in reverse order, even if the client has gone away. If money arrives for an order that was already cancelled, it is refunded.

## Test

```bash
make lint
make test-all                          # Go and Node tests
cd api-gateway && E2E=1 go test ./e2e  # starts the platform with Docker and buys something, twice
```

Tests that need PostgreSQL are skipped unless you name an empty database. For the product, order and payment service: `TEST_DATABASE_URL=postgres://... go test ./...`. For the user service: `TEST_DATABASE=1 DATABASE_HOST=... DATABASE_NAME=... npm test`.

The files in `contracts/` are the messages on RabbitMQ. The sender and the receiver both test against them.

After changing a file in `proto/`, run `make proto-generate`.

## Kubernetes

```bash
make docker-build-all    # images ecommerce/<service>:latest
make k8s-deploy          # plain manifests from k8s/base, creates random secrets
```

or with Helm, with the secrets in your own `values.local.yaml` (see `secrets` in `k8s/helm/values.yaml`):

```bash
make helm-install
```

The ingress answers at `api.ecommerce.local`. The manifests are checked against the Kubernetes schema, but have not been run on a real cluster. The included databases are single instances with well-known passwords; use managed ones for anything serious.

## What it does not do

- No shopping cart, no web shop, no push notifications (they are only logged).
- Search is a simple text match in PostgreSQL, not a search engine.
- The services trust the identity headers from the gateway. Do not expose them directly.
- The saga keeps no log of its steps, and nothing finishes a broken one by itself. If the order service is killed in the middle of an order, or a service is down while an order is undone, stock stays reserved or a refund stays open until somebody cancels the order (again). For an order that was being created this works after a minute. A payment that went through is still picked up through its event.
- Unpaid orders do not expire. An order without `payment_method_id` holds its stock until it is paid or cancelled.
- If RabbitMQ is down, orders still work, but the e-mails for an order made in that time can be lost.
- Refresh tokens are not stored, so a single one cannot be revoked before it expires after seven days.
- One currency (USD), one tax rate (8 %), one shipping price.

## License

[MIT](LICENSE)
