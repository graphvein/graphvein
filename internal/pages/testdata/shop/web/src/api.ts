export function loadOrders() {
  return fetch('/api/orders').then((r) => r.json());
}

export function placeOrder(order: unknown) {
  return fetch('/api/orders', { method: 'POST', body: JSON.stringify(order) });
}
