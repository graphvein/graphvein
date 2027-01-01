const express = require("express");
const app = express();
class HttpError extends Error { constructor(status, m) { super(m); this.status = status; } }
const tick = (n = 1) => new Promise((r) => setTimeout(r, n));
function token(req) { return req.headers.authorization; }
async function check(req) { if (!token(req)) throw new HttpError(401, "x"); }
async function slow(req) { await tick(20); if (!token(req)) throw new HttpError(401, "x"); }
function same(req) { if (!token(req)) throw new HttpError(401, "x"); }
async function who(req) { return token(req) ? { id: 1 } : null; }
function rejects(req) { return token(req) ? Promise.resolve(1) : Promise.reject(new HttpError(401, "x")); }
function made(req) { return new Promise((yes, no) => { if (!token(req)) no(new HttpError(401, "x")); else yes(1); }); }
function chained(req) { return tick().then(() => { if (!token(req)) throw new HttpError(401, "x"); }); }
function viaName(req) { const p = check(req); return p; }
class Guard { async check(req) { if (!token(req)) throw new HttpError(401, "x"); } who = async (req) => token(req) ? { id: 1 } : null; static async must(req) { if (!token(req)) throw new HttpError(401, "x"); } }
const guard = new Guard();
const run1 = async (f) => { f(); };
const run2 = (f) => f();
const run3 = async (f) => { try { await f(); } catch (e) { console.debug("x"); } };
const run4 = async (f) => { await f(); };
const wrap = (f) => (req, res, next) => { f(req, res).catch(next); };
const wrapLoose = (f) => (req, res, next) => { f(req, res).catch(() => {}); next(); };
const ok = (req, res) => { if (!res.headersSent) res.json([1]); };

app.get("/a1", async (req, res, next) => { const p = check(req); try { await p; } catch (e) {} next(); }, ok);
app.get("/a2", async (req, res, next) => { const p = check(req); next(); await p; }, ok);
app.get("/a3", async (req, res) => { const p = slow(req); res.json([1]); await p; });
app.get("/a4", async (req, res, next) => { const p = check(req); await tick(); await p; next(); }, ok);
app.get("/a5", async (req, res, next) => { let p; try { p = check(req); } catch (e) { return res.status(401).end(); } try { await p; } catch (e) { return res.status(401).end(); } next(); }, ok);
app.get("/a6", async (req, res, next) => { const p = who(req); if (!p) return res.status(401).end(); setTimeout(async () => { await p; }, 1); next(); }, ok);
app.get("/a7", async (req, res, next) => { const p = who(req); const f = async () => { const u = await p; return u; }; next(); }, ok);
app.get("/b1", async (req, res, next) => { await Promise.any([check(req), tick()]); next(); }, ok);
app.get("/b2", async (req, res, next) => { await Promise.race([slow(req), tick()]); next(); }, ok);
app.get("/b3", async (req, res, next) => { await Promise.any([check(req), rejects(req)]); next(); }, ok);
app.get("/b4", async (req, res, next) => { const [u] = await Promise.allSettled([who(req)]); if (!u) return res.status(401).end(); next(); }, ok);
app.get("/b5", async (req, res, next) => { const u = await Promise.all([who(req)]); if (!u) return res.status(401).end(); next(); }, ok);
app.get("/b6", async (req, res, next) => { const list = [check(req)]; await Promise.all(list); next(); }, ok);
app.get("/c1", (req, res, next) => { rejects(req); next(); }, ok);
app.get("/c2", (req, res, next) => { made(req); next(); }, ok);
app.get("/c3", (req, res, next) => { chained(req); next(); }, ok);
app.get("/c4", (req, res, next) => { viaName(req); next(); }, ok);
app.get("/c5", async (req, res, next) => { await rejects(req); next(); }, ok);
app.get("/c6", async (req, res, next) => { await made(req); next(); }, ok);
app.get("/c7", async (req, res, next) => { await chained(req); next(); }, ok);
app.get("/c8", async (req, res, next) => { await viaName(req); next(); }, ok);
app.get("/c9", (req, res, next) => { const u = made(req); if (!u) return res.status(401).end(); next(); }, ok);
app.get("/d1", (req, res, next) => { guard.check(req); next(); }, ok);
app.get("/d2", async (req, res, next) => { await guard.check(req); next(); }, ok);
app.get("/d3", (req, res, next) => { const u = guard.who(req); if (!u) return res.status(401).end(); next(); }, ok);
app.get("/d4", (req, res, next) => { Guard.must(req); next(); }, ok);
app.get("/d5", (req, res, next) => { check.call(null, req); next(); }, ok);
app.get("/d6", (req, res, next) => { check?.(req); next(); }, ok);
app.get("/e1", (req, res, next) => { [1].forEach(async () => { await check(req); }); next(); }, ok);
app.get("/e2", (req, res, next) => { [1].map(async () => { await check(req); }); next(); }, ok);
app.get("/e3", async (req, res, next) => { await Promise.all([1].map(async () => { await check(req); })); next(); }, ok);
app.get("/e4", (req, res, next) => { (async () => { await check(req); })(); next(); }, ok);
app.get("/e5", async (req, res, next) => { await (async () => { await check(req); })(); next(); }, ok);
app.get("/e6", (req, res, next) => { [1].forEach(() => { same(req); }); next(); }, ok);
app.get("/e7", (req, res, next) => { setImmediate(() => { check(req); }); next(); }, ok);
app.get("/f1", async (req, res, next) => { await run1(() => check(req)); next(); }, ok);
app.get("/f2", async (req, res, next) => { await run2(() => check(req)); next(); }, ok);
app.get("/f3", async (req, res, next) => { await run3(() => check(req)); next(); }, ok);
app.get("/f4", async (req, res, next) => { await run4(() => check(req)); next(); }, ok);
app.get("/f5", async (req, res, next) => { run2(() => check(req)); next(); }, ok);
app.get("/f6", async (req, res, next) => { await run4(() => { check(req); }); next(); }, ok);
app.get("/f7", wrap(async (req, res) => { await check(req); res.json([1]); }));
app.get("/f8", wrap(async (req, res) => { check(req); res.json([1]); }));
app.get("/f9", wrapLoose(async (req, res) => { await check(req); }), ok);
app.get("/g1", (req, res, next) => { req.user = who(req); next(); }, (req, res) => { if (!req.user) return res.status(401).end(); res.json([1]); });
app.get("/g2", async (req, res, next) => { req.user = await who(req); next(); }, (req, res) => { if (!req.user) return res.status(401).end(); res.json([1]); });
app.get("/g3", (req, res, next) => { req.auth = { user: who(req) }; next(); }, (req, res) => { if (!req.auth.user) return res.status(401).end(); res.json([1]); });
app.get("/g4", (req, res, next) => { check(req).then(() => next(), () => next()); }, ok);
app.get("/g5", (req, res, next) => { check(req).then(next).catch(next); }, ok);
app.get("/g6", (req, res, next) => { check(req).finally(() => next()); }, ok);
app.get("/g7", (req, res, next) => check(req).then(() => next()), ok);
app.get("/g8", (req, res, next) => { try { return check(req).then(() => next()); } catch (e) { return next(); } }, ok);
app.get("/g9", (req, res, next) => { who(req).then((u) => { if (!u) return res.status(401).end(); next(); }); }, ok);
app.get("/h1", (req, res) => { const { id } = who(req); if (id === null) return res.status(401).end(); res.json([1]); });
app.get("/h2", (req, res) => { const u = who(req); if (!u.id) return res.status(401).end(); res.json([1]); });
app.get("/h3", (req, res) => { const u = who(req); if (u === null || u === undefined) return res.status(401).end(); res.json([1]); });
app.get("/h4", (req, res) => { const u = who(req) || null; if (!u) return res.status(401).end(); res.json([1]); });
app.get("/h5", async (req, res) => { const u = (await who(req)) ?? null; if (!u) return res.status(401).end(); res.json([1]); });
app.get("/h6", async (req, res) => { const u = req.query.x ? await who(req) : who(req); if (!u) return res.status(401).end(); res.json([1]); });
app.get("/h7", (req, res) => { const has = !!who(req); if (!has) return res.status(401).end(); res.json([1]); });
app.get("/h8", async (req, res) => { const f = async () => !!(await who(req)); if (!f()) return res.status(401).end(); res.json([1]); });
app.get("/h9", async (req, res) => { const f = async () => !!(await who(req)); if (!(await f())) return res.status(401).end(); res.json([1]); });
process.on("unhandledRejection", () => {});
if (require.main === module) app.listen(3000);
module.exports = app;
