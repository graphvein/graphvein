// A function with members written onto it.
function gate(req, res, next) {
  if (req.query.gate !== 'open') return res.sendStatus(423);
  next();
}

module.exports = gate;
module.exports.half = (req, res, next) => {
  if (!req.query.half) return res.sendStatus(424);
  next();
};
