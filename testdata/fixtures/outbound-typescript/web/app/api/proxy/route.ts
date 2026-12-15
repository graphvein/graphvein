// A route handler runs on the server (side route_file).
export async function GET() {
  return fetch(`${process.env.ORDERS_URL}/orders`);
}
