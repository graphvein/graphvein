class C { get = (req, res) => { res.json({ v: req.query.s }); }; m(req, res) { res.json({ v: req.query.s }); } }
module.exports = new C();
