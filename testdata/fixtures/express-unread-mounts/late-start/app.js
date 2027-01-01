import express from "express";

const app = express();
app.delete("/db", (req, res) => res.status(204).end());
export default app;
