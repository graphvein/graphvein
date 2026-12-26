import { publish } from '../src/app';

test('publishes orders.created', () => {
  publish('orders.created', {});
});
