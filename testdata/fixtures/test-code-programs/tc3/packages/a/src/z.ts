import express from "express"; const app = express(); app.get("/z", (q: any, s: any) => s.json({})); app.listen(1);
it("runs", () => {});
