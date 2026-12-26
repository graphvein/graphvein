export function save(order: { id: string }) {
  return query('INSERT INTO orders (id) VALUES ($1)', order.id);
}

export function settle(order: { id: string }) {
  return query("UPDATE orders SET state = 'settled' WHERE id = $1", order.id);
}

function query(sql: string, ...values: string[]) {
  return { sql, values };
}
