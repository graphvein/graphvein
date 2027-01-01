const app = require('express')();
const router = require('express').Router();
function list(req, res) { res.json([]); }
router.get('/posts', list);
app.get('/health', list);
app.use('/api', router);
require('./setup').setup(app);
app.listen(3000);
