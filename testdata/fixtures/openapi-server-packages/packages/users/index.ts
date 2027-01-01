import express from "express";
import { orders } from "@t212p/orders";
export const users = express.Router();
users.get("/list", (req, res) => res.json([]));
users.use("/orders", orders);
