import express from "express";
export const orders = express.Router();
orders.get("/open", (req, res) => res.json([]));
