import express from 'express';
import { save, settle } from './store';

const app = express();

// Topics are configured with ORDERS_TOPIC.
const TOPIC = process.env.ORDERS_TOPIC ?? 'orders.created';

app.post('/orders', (req, res) => {
  save(req.body);
  publish('orders.created', req.body);
  res.sendStatus(201);
});

app.get('/orders/:id', showOrder);

export function showOrder(req: express.Request, res: express.Response) {
  res.json({ id: req.params.id, topic: TOPIC });
}

export function publish(topic: string, body: unknown) {
  console.log('publishing', topic, body);
}
