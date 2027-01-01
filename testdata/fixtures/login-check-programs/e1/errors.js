class ApiError extends Error { constructor(status, m) { super(m); this.status = status; } }
const unauthorized = (m) => new ApiError(401, m);
const notFound = (m) => new ApiError(404, m);
function fail(res, code) { const b = { code }; return res.status(code).json(b); }
function denied(res) { const b = { e: 1 }; return res.status(401).json(b); }
function limitReached(res) { const b = { e: 1 }; return res.status(429).json(b); }
module.exports = { ApiError, unauthorized, notFound, fail, denied, limitReached };
