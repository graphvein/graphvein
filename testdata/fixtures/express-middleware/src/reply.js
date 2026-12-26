exports.deny = (res, reason) => {
  res.set('X-Denied', reason);
  res.status(403).json({ denied: reason });
};
