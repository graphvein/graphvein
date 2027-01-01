import express from "express";
export const stub = express();
stub.get("/stub3", (q, r) => { r.json([1]); });
