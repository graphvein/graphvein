// Stands for middleware of a package outside the repository that leaves
// the response as it is, and calls the functions given to it.
const pass = (req, res, next) => next();
module.exports = () => pass;
module.exports.guard = pass;
module.exports.gate = (options) => (req, res, next, cb) => {
  const call = (o) => { for (const v of Object.values(o || {})) if (typeof v === 'function' && v.length > 1) v(req, res); else if (v && typeof v === 'object') call(v); };
  call(options);
  (typeof next === 'function' ? next : cb)();
};
