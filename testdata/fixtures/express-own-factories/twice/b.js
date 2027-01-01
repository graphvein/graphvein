const make = require('./make');
const app = make('b');
function list(req, res) { res.json([]); }
app.get('/b', list);
app.listen(3000);
