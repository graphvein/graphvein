const create = require('../create');
const app = create();
app.get('/only-one', (req, res) => res.json({}));
app.listen(0);
