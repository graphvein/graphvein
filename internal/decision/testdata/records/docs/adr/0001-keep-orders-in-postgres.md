# 1. Keep orders in Postgres

Date: 2025-02-03

## Status

Accepted

## Decision

Orders live in one table, written by `services/orders/store.go` and read by
[the list](../../services/orders/list.go#L4). `GET /api/orders/{id}` stays as it
is, and `/api/orders` keeps both methods. The `orders` service owns it.

```
GET /api/example
`services/orders/example.go`
```
