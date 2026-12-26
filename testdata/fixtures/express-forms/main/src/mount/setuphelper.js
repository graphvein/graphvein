const st = (req, res, next) => { res.status(202); next(); };
module.exports = (a) => { a.use(st); };
