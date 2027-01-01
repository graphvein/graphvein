const make = require('./make');
module.exports = () => { const admin = make(); admin.delete('/db', drop); return admin; };
function drop(req, res) { res.status(204).end(); }
