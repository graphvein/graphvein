// The module itself is the middleware.
module.exports = function stamp(req, res, next) {
  res.set('X-Stamp', 'on');
  res.set({ 'X-Frame': 'no', 'X-Trace': req.id || 'none' });
  res.locals.at = 1;
  res.startedAt = 2;
  res.on('finish', () => {
    if (res.statusCode >= 500) console.error('failed');
  });
  next();
};
