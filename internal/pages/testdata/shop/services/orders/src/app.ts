// Copyright 2026 The shop authors.
import express from 'express';
import { listOrders, findOrder, addOrder } from './store';
import { sendMail } from './mail';

const app = express();

app.get('/api/orders', showOrders);
app.get('/api/orders/:id', showOrder);
app.post('/api/orders', createOrder);

/** Answers the list of orders of the last 30 days. */
export async function showOrders(_req: express.Request, res: express.Response) {
  res.json(await listOrders());
}

export async function showOrder(req: express.Request, res: express.Response) {
  res.json(await findOrder(req.params.id));
}

// Stores the order first, so that a failed mail loses nothing.
export async function createOrder(req: express.Request, res: express.Response) {
  const order = await addOrder(req.body);
  await sendMail(order.id);
  res.status(201).json(order);
}

app.listen(3000);
