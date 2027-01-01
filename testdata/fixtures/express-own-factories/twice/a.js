const make = require('./make');
const app = make('a');
function list(req, res) { res.json([]); }
app.get('/a', list);
app.listen(3000);
