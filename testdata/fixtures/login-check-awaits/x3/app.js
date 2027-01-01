const express = require("express");
const app = express();
class HttpError extends Error { constructor(status, m) { super(m); this.status = status; } }
const tick = (n = 1) => new Promise((r) => setTimeout(r, n));
function token(req) { return req.headers.authorization; }
async function check(req) { if (!token(req)) throw new HttpError(401, "x"); }
async function who(req) { return token(req) ? { id: 1 } : null; }
function same(req) { if (!token(req)) throw new HttpError(401, "x"); }
const need = async (req, res, next) => { const u = await who(req); if (!u) return res.status(401).end(); req.user = u; next(); };
const needBad = (req, res, next) => { const u = who(req); if (!u) return res.status(401).end(); req.user = u; next(); };
const role = (r) => async (req, res, next) => { await check(req); next(); };
const roleBad = (r) => async (req, res, next) => { check(req); next(); };
const both = (req, res, next) => { need(req, res, next); };
const bothBad = async (req, res, next) => { need(req, res, () => {}); next(); };
const viaTry = async (req, res, next) => { try { await check(req); next(); } catch (e) { next(e); } };
const viaTryBad = async (req, res, next) => { try { check(req); next(); } catch (e) { next(e); } };
const ok = (req, res) => { if (!res.headersSent) res.json([1]); };
const other = (f) => async (req, res, next) => { try { await f(req, res, next); } catch (e) { next(e); } };
app.get("/a1", need, ok);
app.get("/a2", needBad, ok);
app.get("/a3", role("x"), ok);
app.get("/a4", roleBad("x"), ok);
app.get("/a5", both, ok);
app.get("/a6", bothBad, ok);
app.get("/a7", viaTry, ok);
app.get("/a8", viaTryBad, ok);
app.get("/b1", async (req, res) => { const p = check(req); res.write("x"); await p; res.end(); });
app.get("/b2", async (req, res) => { const p = check(req); const d = await tick(); await p; res.json([1]); });
app.get("/b3", async (req, res) => { const [a] = [await who(req)]; if (!a) return res.status(401).end(); res.json([1]); });
app.get("/b4", async (req, res) => { let u = who(req); u = await u; if (!u) return res.status(401).end(); res.json([1]); });
app.get("/b5", async (req, res) => { let e = null; await check(req).catch((x) => { e = x; }); if (e) return res.status(401).end(); res.json([1]); });
app.get("/b6", async (req, res) => { const good = await check(req).then(() => true, () => false); if (!good) return res.status(401).end(); res.json([1]); });
app.get("/b7", async (req, res) => { const good = check(req).then(() => true, () => false); if (!good) return res.status(401).end(); res.json([1]); });
app.get("/b8", async (req, res) => { const p = check(req).catch(() => null); await p; res.json([1]); });
app.get("/b9", async (req, res) => { const jobs = []; jobs.push(check(req)); await Promise.allSettled(jobs); res.json([1]); });
app.get("/c1", (req, res, next) => { same(req); next(); }, ok);
app.get("/c2", (req, res, next) => { Promise.resolve(check(req)).then(() => next(), next); }, ok);
app.get("/c3", (req, res, next) => { Promise.resolve().then(() => check(req)); next(); }, ok);
app.get("/c4", other(async (req, res) => { check(req); res.json([1]); }));
app.get("/c5", async (req, res) => { if (await who(req) === null) return res.status(401).end(); res.json([1]); });
app.get("/c6", async (req, res) => { switch (who(req)) { case null: return res.status(401).end(); } res.json([1]); });
app.get("/c7", async (req, res) => { const u = who(req); if (!(await u)) return res.status(401).end(); res.json([1]); });
app.get("/c8", async (req, res) => { const p = check(req); if (req.query.fast) return res.json([1]); await p; res.json([1]); });
process.on("unhandledRejection", () => {});
if (require.main === module) app.listen(3000);
module.exports = app;
