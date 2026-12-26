import express from "express";

const app = express();
app.post("/entries", (req, res) => res.end());
app.get("/entries/:id", (req, res) => res.json({}));
app.listen(7000);
