import express from "express";
import fetch from "node-fetch";

const app = express();
const billingHost = process.env.BILLING_HOST || "billing";

// The value Compose sets (SI-V4).
app.post("/orders", async (req, res) => {
  await fetch(`${process.env.BILLING_URL}/invoices`, { method: "POST" });
  res.end();
});

// The default in the code (SI-V3) and a path billing has no route for.
app.get("/orders/:id", async (req, res) => {
  await fetch(`http://${billingHost}:8080/invoices/${req.params.id}`);
  await fetch("http://billing:8080/chargebacks");
  res.end();
});

// A service with a build folder, a public host a deployment file names and
// one none names.
app.get("/basket", async (req, res) => {
  await fetch("http://cart:8080/cart");
  await fetch(`${process.env.PARTNER_URL}/invoices`, { method: "POST" });
  await fetch("https://api.outside-pay.dev/invoices", { method: "POST" });
  res.end();
});

app.listen(8080);
