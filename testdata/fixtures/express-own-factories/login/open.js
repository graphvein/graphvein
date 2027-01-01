const make = require('./make');
const app = make();
app.get('/private', (req, res) => res.json({}));
app.listen(3000);
