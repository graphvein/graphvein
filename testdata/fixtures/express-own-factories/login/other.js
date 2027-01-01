const make = require('./make');
const app = make();
app.get('/other', (req, res) => res.json({}));
app.listen(3000);
