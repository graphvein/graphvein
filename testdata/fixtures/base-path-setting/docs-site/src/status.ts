import axios from "axios";

const http = axios.create({ baseURL: import.meta.env.VITE_STATUS_URL });

export async function status() {
  // UP-24: no program of the repository builds these pages in, and two serve
  // routes, so nothing says which server the address leads to.
  await http.get("/orders/recent");
  await http.get("/jobs/finished");
}
