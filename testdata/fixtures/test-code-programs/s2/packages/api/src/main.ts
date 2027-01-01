import express from "express";
const app = express();
app.get("/a", (q, r) => { r.json([1]); });
app.listen(1);
