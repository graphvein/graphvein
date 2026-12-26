// Another service: the patch does not reach it.
const express = require('express');
const app = express();
const router = express.Router();
app.get('/o/own', (req, res) => { res.json({ a: 1 }); });
router.get('/routed', (req, res) => { res.json({ a: 1 }); });
app.use('/o', router);
module.exports = app;
