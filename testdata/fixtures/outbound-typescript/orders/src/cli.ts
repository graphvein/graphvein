// The Node.js entry orders/package.json's bin names: side import_graph.
export async function sync() {
  return fetch(`${process.env.USERS_URL}/users`);
}

sync();
