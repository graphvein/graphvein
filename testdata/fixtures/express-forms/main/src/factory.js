// Row SH-E48: what a factory of the repository makes.
exports.createHandlers = (deps) => {
  const list = async (req, res) => { if (req.query.s === 'no') return res.status(400).json({ message: 'no' }); res.json({ list: deps.n }); };
  async function read(req, res) { res.status(201).json({ read: 1 }); }
  return { list, get: read, inline: (req, res) => { res.json({ inline: 1 }); }, method(req, res) { res.json({ method: 1 }); }, outer, made: wrap(list) };
};
exports.createHandler = (to) => {
  return (req, res) => { res.redirect(to); };
};
exports.createDeclared = () => { return handler; function handler(req, res) { res.json({ declared: 1 }); } };
exports.branches = (x) => { if (x) return { list: (req, res) => { res.json({ a: 1 }); } }; return { list: (req, res) => { res.json({ b: 1 }); } }; };
exports.spreads = (x) => ({ before: (req, res) => { res.json({ before: 1 }); }, ...x, after: (req, res) => { res.json({ after: 1 }); } });
exports.twice = () => ({ list: (req, res) => { res.json({ first: 1 }); }, list: (req, res) => { res.json({ second: 1 }); } });
exports.later = async () => ({ list: (req, res) => { res.json({ later: 1 }); } });
exports.wrap = wrap;
function wrap(fn) { return (req, res, next) => Promise.resolve(fn(req, res, next)).catch(next); }
function outer(req, res) { res.json({ outer: 1 }); }
// A function the factory gives another value is not the one written.
exports.reassigned = (deps) => { function h(req, res) { res.json({ a: 1 }); } h = deps.wrap(h); return h; };
exports.reassignedMember = (deps) => { function h(req, res) { res.json({ a: 1 }); } h = deps.wrap(h); return { h }; };
exports.reassignedPattern = (deps) => { function h(req, res) { res.json({ a: 1 }); } [h] = [deps.wrap(h)]; return h; };
