const express = require("express");
const { PrismaClient } = require("@prisma/client");
const { trace } = require("@opentelemetry/api");
const pRetry = require("p-retry");
const prisma = new PrismaClient();
const app = express();

const traced = async (name, fn) => trace.getTracer("a").startActiveSpan(name, async (span) => {
  try { return await fn(span); } finally { span.end(); }
});
const own = async (fn) => { const span = { set() {} }; const r = await fn(span); return r; };
const find = async (db, req) => {
  const key = await db.key.findFirst({ where: { key: req.headers.authorization } });
  return key ? { ok: true } : { ok: false, status: 401 };
};
const inTransaction = (req) => prisma.$transaction(async (tx) => find(tx, req));
const inTrace = (req) => traced("check", async (span) => { span.setAttribute("a", 1); return find(prisma, req); });
const inRetry = (req) => pRetry(async (n) => { if (n.toString() === "9") return null; return find(prisma, req); });
const inOwn = (req) => own(async (span) => { span.set("a"); return find(prisma, req); });
const refuse = (check) => async (req, res, next) => {
  const a = await check(req);
  if (!a.ok) return res.status(a.status).end();
  next();
};
const ok = (req, res) => { res.json([1]); };

app.get("/transaction", refuse(inTransaction), ok);
app.get("/trace", refuse(inTrace), ok);
app.get("/retry", refuse(inRetry), ok);
app.get("/own", refuse(inOwn), ok);
const code = (check) => async (req) => {
  const a = await check(req);
  return a.success ? 0 : a.error.httpCode;
};
const nested = (req) => prisma.$transaction(async (tx) => {
  const key = await tx.key.findFirst({ where: { key: req.headers.authorization } });
  return key ? { success: true } : { success: false, error: { httpCode: 401 } };
});
const nestedTrace = (req) => traced("check", async (span) => { span.setAttribute("a", 1); return nested(req); });
app.get("/nested", async (req, res) => { const a = await nested(req); if (!a.success) return res.status(a.error.httpCode).end(); res.json([1]); });
app.get("/nested-trace", async (req, res) => { const a = await nestedTrace(req); if (!a.success) return res.status(a.error.httpCode).end(); res.json([1]); });
app.get("/code", async (req, res) => { const c = await code(nested)(req); if (c) return res.status(c).end(); res.json([1]); });
app.get("/writes", async (req, res) => { await prisma.$transaction(async (tx) => { await tx.key.create({ data: {} }); }); res.json([1]); });
app.listen(3000);
