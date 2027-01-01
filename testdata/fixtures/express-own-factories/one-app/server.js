require('./a');
const app = require('./app')();
app.get('/one', (req, res) => res.json({}));
app.listen(3000);
