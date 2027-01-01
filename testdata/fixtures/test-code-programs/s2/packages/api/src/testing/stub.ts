import express from "express";
export const stub = express();
stub.get("/stub", (q, r) => { r.json([1]); });
