exports.viaRes = (res) => res.req.query.s;
exports.pick = (o, k) => o[k];
exports.dflt = (req, q = req.query.s) => q;
exports.nested = (req) => { const f = () => req.query.s; return f(); };
exports.shadow = (req) => { return ((r) => r.query.s)(req); };
exports.obj = ({ req }) => req.query.s;
exports.destr = ({ query }) => query.s;
exports.later = function () { return this.req.query.s; };
class K { constructor(req) { this.req = req; } get() { return this.req.query.s; } }
exports.K = K;
exports.ret = (req) => req;
