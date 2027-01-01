import express from "express";
export const admin = express();
admin.delete("/db", (req, res) => res.status(204).end());
