import express from "express";
export const app = express();
app.delete("/db", (req, res) => res.status(204).end());
