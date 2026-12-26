import axios from "axios";

const http = axios.create({ baseURL: import.meta.env.VITE_BASE_PATH });
const shop = axios.create({ baseURL: import.meta.env.VITE_SHOP_PATH });

export async function load(id: string, year: number) {
  // UP-24: both sides stand behind a value nobody reads.
  await shop.get(`/cart/items/${id}`);
  await shop.post("/cart/items", { id });
  await http.get(`/v1/customers/${id}`);
  await http.get(`/v1/reports/${year}`);
  await http.get("/tickets/open");
  // UP-24 for a path known from its start.
  await axios.get("/shop/inner/stock/levels");
  // UP-1 without a known path behind the value: the older rows.
  await http.get("/reports/daily");
  // UP-18: no route of this method.
  await shop.delete(`/cart/items/${id}`);
  // UP-16: one literal segment is not enough.
  await shop.get("/healthz");
  // UP-24: a catch-all takes every path.
  await shop.get("/static/files/site.css");
  // UP-24: the jobs program has nothing to do with these pages.
  await http.get("/jobs/finished");
}
