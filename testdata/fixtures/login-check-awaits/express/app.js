const express = require("express");
const app = express();
class HttpError extends Error { constructor(status, m) { super(m); this.status = status; } }
const tick = () => new Promise((r) => setTimeout(r, 1));
function token(req) { return req.headers.authorization; }
async function check(req) { if (!token(req)) throw new HttpError(401, "x"); }
async function slow(req) { await tick(); if (!token(req)) throw new HttpError(401, "x"); }
function same(req) { if (!token(req)) throw new HttpError(401, "x"); }
const passed = (req) => check(req);
const kept = async (req) => { return check(req); };
async function who(req) { return token(req) ? { id: 1 } : null; }
function whoNow(req) { return token(req) ? { id: 1 } : null; }
async function answers(req, res) { if (!token(req)) { res.status(401).end(); return false; } return true; }
async function answersLate(req, res) { await tick(); if (!token(req)) { if (!res.headersSent) res.status(401).end(); return false; } return true; }
async function guard(req, res, next) { await tick(); if (!token(req)) return res.status(401).end(); next(); }
const ok = (req, res) => { if (!res.headersSent) res.json([1]); };

app.get("/a1", (req, res, next) => { check(req); next(); }, ok);
app.get("/a2", async (req, res, next) => { await check(req); next(); }, ok);
app.get("/a3", (req, res, next) => { same(req); next(); }, ok);
app.get("/a4", (req, res, next) => { passed(req); next(); }, ok);
app.get("/a5", async (req, res, next) => { await passed(req); next(); }, ok);
app.get("/a6", (req, res, next) => { kept(req); next(); }, ok);
app.get("/a7", async (req, res, next) => { await kept(req); next(); }, ok);
app.get("/a8", async (req, res, next) => { slow(req); next(); }, ok);
app.get("/a9", (req, res, next) => { void check(req); next(); }, ok);
app.get("/b1", (req, res) => { const u = who(req); if (!u) return res.status(401).end(); res.json([1]); });
app.get("/b2", async (req, res) => { const u = await who(req); if (!u) return res.status(401).end(); res.json([1]); });
app.get("/b3", (req, res) => { const u = whoNow(req); if (!u) return res.status(401).end(); res.json([1]); });
app.get("/b4", async (req, res) => { const p = who(req); const u = await p; if (!u) return res.status(401).end(); res.json([1]); });
app.get("/b5", (req, res) => { if (!who(req)) return res.status(401).end(); res.json([1]); });
app.get("/b6", async (req, res) => { if (!(await who(req))) return res.status(401).end(); res.json([1]); });
app.get("/b7", async (req, res) => { const [u] = await Promise.all([who(req), tick()]); if (!u) return res.status(401).end(); res.json([1]); });
app.get("/b8", async (req, res) => { let u; u = who(req); if (!u) return res.status(401).end(); res.json([1]); });
app.get("/c1", (req, res, next) => { check(req).then(() => next()).catch(next); }, ok);
app.get("/c2", (req, res, next) => { check(req).then(() => next(), next); }, ok);
app.get("/c3", (req, res, next) => { check(req).catch(() => {}); next(); }, ok);
app.get("/c4", async (req, res, next) => { await check(req).catch(() => {}); next(); }, ok);
app.get("/c5", async (req, res, next) => { await Promise.all([check(req), tick()]); next(); }, ok);
app.get("/c6", async (req, res, next) => { Promise.all([check(req), tick()]); next(); }, ok);
app.get("/c7", async (req, res, next) => { await Promise.allSettled([check(req)]); next(); }, ok);
app.get("/c8", async (req, res, next) => { try { check(req); } catch (e) { return res.status(401).end(); } next(); }, ok);
app.get("/c9", async (req, res, next) => { try { await check(req); } catch (e) { return res.status(401).end(); } next(); }, ok);
app.get("/d1", (req, res) => { if (!answers(req, res)) return; ok(req, res); });
app.get("/d2", async (req, res) => { if (!(await answers(req, res))) return; ok(req, res); });
app.get("/d3", (req, res) => { answersLate(req, res); ok(req, res); });
app.get("/d4", async (req, res) => { if (!(await answersLate(req, res))) return; ok(req, res); });
app.get("/d5", (req, res, next) => { guard(req, res, next); }, ok);
app.get("/d6", (req, res, next) => { answersLate(req, res); next(); }, ok);
app.get("/e1", (req, res) => { try { same(req); } finally { return res.json([1]); } });
app.get("/e2", (req, res) => { try { same(req); } finally { req.done = 1; } res.json([1]); });
app.get("/e3", (req, res, next) => { try { same(req); } finally { next(); } }, ok);
app.get("/e4", (req, res) => { try { same(req); } catch (e) { throw e; } finally { return res.json([1]); } });
app.get("/e5", (req, res) => { try { same(req); } catch (e) { return res.status(401).end(); } finally { req.done = 1; } res.json([1]); });
app.get("/e6", (req, res) => { let y = true; try { same(req); y = false; } catch (e) { y = true; } finally { if (y) return res.status(401).end(); } res.json([1]); });
app.get("/e7", (req, res) => { for (const x of [1]) { try { same(req); } finally { continue; } } res.json([1]); });
app.get("/e8", (req, res) => { try { same(req); } finally { same(req); } res.json([1]); });
process.on("unhandledRejection", () => {});
if (require.main === module) app.listen(3000);
module.exports = app;
