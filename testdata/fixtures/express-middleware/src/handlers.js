function show(req, res) {
  res.json({ lang: req.query.lang });
}

module.exports = { show };
