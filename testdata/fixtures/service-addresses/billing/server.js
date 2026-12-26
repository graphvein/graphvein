import express from "express";

const app = express();
app.get("/", (req, res) => res.end());
app.post("/invoices", (req, res) => res.end());
app.get("/invoices/:id", (req, res) => res.json({}));
app.listen(8080);
