import axios from "axios";

// Row UP-24's refusals: each base reaches something else than one value of the
// server, though every path below has the shape of one of its routes.
const github = axios.create({ baseURL: import.meta.env.VITE_GITHUB_API });
const model = axios.create({ baseURL: import.meta.env.VITE_LLM_URL || "https://api.example.com" });
const other = axios.create({ baseURL: import.meta.env.VITE_OTHER_API });
const mixed = axios.create({ baseURL: import.meta.env.VITE_MIXED });

export async function outside() {
  // web/.env.example gives the variable a host outside.
  await github.get("/tickets/open");
  // The code gives the base a host outside.
  await model.get("/tickets/open");
  // Another call below this base names an address no route has.
  await other.get("/tickets/open");
  await other.get("/billing/plans/current");
  // Two values of the server for one base.
  await mixed.get("/tickets/open");
  await mixed.post("/cart/items", {});
}
