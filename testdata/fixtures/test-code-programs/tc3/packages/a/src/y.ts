import express from "express"; const app = express(); app.get("/y", (q: any, s: any) => s.json({})); app.listen(1); if (import.meta.vitest) { const { it } = import.meta.vitest; it("a", () => {}); }
