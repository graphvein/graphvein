// Middleware that changes what the handler sends (SH-E25), each refused.
exports.setsStatus = (req, res, next) => {
  res.status(202);
  next();
};

exports.setsType = (req, res, next) => {
  res.header('Content-Type', 'text/plain');
  next();
};

exports.setsTypeByName = (req, res, next) => {
  res.attachment('report.csv');
  next();
};

exports.replacesJson = (req, res, next) => {
  const send = res.json;
  res.json = (body) => {
    return send.call(res, { data: body });
  };
  next();
};

exports.setsStatusOnError = (req, res, next) => {
  if (req.query.soft) {
    res.status(203);
  }
  next();
};

const KEPT = {};
function keep(target, value) {
  target.kept = value;
}

exports.passesResponse = (req, res, next) => {
  keep(KEPT, { res });
  res.statusCode = 206;
  next();
};

// It never passes a request on: the handler does not run.
exports.closed = (req, res) => {
  res.status(410).json({ gone: true });
};

// Four parameters: Express never calls it for a request without an error.
exports.onError = (err, req, res, next) => {
  res.status(500).json({ failed: req.query.debug });
};

// SH-E43: fields written on the request.
exports.stampBody = (req, res, next) => {
  req.body.owner = 'server';
  req.body.title = String(req.body.title || '').trim();
  next();
};

exports.replacesQuery = (req, res, next) => {
  req.body = { ...req.body, seen: true };
  next();
};
