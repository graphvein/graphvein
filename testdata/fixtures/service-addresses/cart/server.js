import express from "express";

const app = express();
app.get("/cart", (req, res) => res.json([]));
app.listen(8080);
