import express from "express"; const app = express(); app.get("/x", (q: any, s: any) => s.json({})); app.listen(1);
