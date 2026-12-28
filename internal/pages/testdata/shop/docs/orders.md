---
title: Orders
---
# Orders

This page explains how orders work.

## Placing an order

`POST /api/orders` stores the order with `addOrder` in
`services/orders/src/store.ts` and then calls `sendMail`.

An order without a customer is refused.

## Reading orders

`GET /api/orders/{id}` answers one order from the table `Order`.
