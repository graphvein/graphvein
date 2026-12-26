// Wrappers of row SH-E51: the accepted forms, then forms it refuses.
const chain = (fn) => (req, res, next) => Promise.resolve(fn(req, res, next)).catch(next);
const block = (fn) => async (req, res, next) => { try { await fn(req, res, next); } catch (error) { next(error); } };
exports.chain = chain;
exports.block = block;
exports.bare = (fn) => (req, res, next) => fn(req, res, next).catch(next);
exports.caught = (fn) => (req, res, next) => { Promise.resolve(fn(req, res, next)).catch((err) => next(err)); };
exports.value = (fn) => (req, res, next) => { const done = fn(req, res, next); return Promise.resolve(done).catch(next); };
exports.rest = function wrap(fn) { return function wrapped(...args) { const result = fn(...args); const next = args[args.length - 1]; return Promise.resolve(result).catch(next); }; };
exports.resolved = (fn) => { const run = (req, res, next) => { return Promise.resolve(fn(req, res, next)).catch(next); }; return run; };
exports.literal = (fn) => async (req, res, next) => { try { await fn(req, res, next); } catch (e) { res.status(500).json({ error: e.message }); } };
exports.plain = (fn) => async (req, res, next) => { try { await fn(req, res, next); } catch (e) { res.json({ error: 1 }); } };
exports.status = (fn) => async (req, res, next) => { try { await fn(req, res, next); } catch (e) { res.status(400); next(e); } };
exports.error = (fn) => async (req, res, next) => { try { return await fn(req, res, next); } catch (e) { if (!res.headersSent) res.status(500).json({ error: 1 }); else next(e); } };
exports.thrown = (fn) => (req, res, next) => fn(req, res, next).catch((e) => { res.status(503).send('later'); });
exports.exported = chain(async (req, res) => { res.status(201).json({ ex: req.query.s }); });
// Refused: each answers, or may answer, otherwise than the function itself.
exports.noSets = (fn) => (req, res, next) => { res.status(202); return fn(req, res, next); };
exports.noSends = (fn) => async (req, res) => { res.json(await fn()); };
exports.noAfter = (fn) => async (req, res, next) => { await fn(req, res); next(); };
exports.noBranch = (fn) => (req, res, next) => { if (req.query.zz) return fn(req, res, next); return res.status(202).json({ w: 1 }); };
exports.noTwice = (fn) => (req, res, next) => { fn(req, res, next); fn(req, res, next); };
exports.noSwapped = (fn) => (req, res, next) => fn(res, req, next);
exports.noLate = (fn) => (req, res, next) => { setImmediate(() => fn(req, res, next)); };
exports.noGiven = (fn) => (req, res, next) => run(fn, req, res, next);
function run(fn, req, res, next) { res.status(202); return fn(req, res, next); }
exports.noReassigned = (fn) => { fn = (req, res) => { res.status(202).json({ r: 1 }); }; return (req, res, next) => fn(req, res, next); };
exports.noOwn = (fn) => { const seen = fn; return (req, res, next) => { res.status(202); return seen(req, res, next); }; };
exports.noFinally = (fn) => async (req, res, next) => { try { await 0; } finally { res.status(202); } return fn(req, res, next); };
exports.noUses = (fn) => (req, res, next) => { req.res.status(202); return fn(req, res, next); };
exports.noType = (fn) => (req, res, next) => { res.type('text/x'); return Promise.resolve(fn(req, res, next)).catch(next); };
exports.noCond = (fn) => (req, res, next) => (req.query.zz ? fn(req, res, next) : res.status(202).json({ w: 1 }));
exports.noArg = (fn) => (req, res, next) => fn(req, { json: () => res.status(202).json({ w: 1 }) }, next);
exports.noNextAfter = (fn) => (req, res, next) => { res.locals.a = 1; Promise.resolve(fn(req, res, next)).then(() => next()); };
exports.noNextCaught = (fn) => async (req, res, next) => { try { await fn(req, res, next); } catch (e) { next(); } };
exports.noThen = (fn) => (req, res, next) => Promise.resolve(res.status(202)).then(() => fn(req, res, next));
