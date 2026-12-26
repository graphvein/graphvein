import express from "express";

const app = express();
app.all("/metrics", (req, res) => res.send(""));
app.get("/orders", (req, res) => res.json([]));
app.listen(3000);
