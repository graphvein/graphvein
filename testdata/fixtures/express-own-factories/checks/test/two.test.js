const create = require('../create');
const app = create();
app.get('/only-two', (req, res) => res.json({}));
app.listen(0);
