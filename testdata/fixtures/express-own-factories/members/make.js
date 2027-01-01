const express = require('express');
module.exports = function make() { const router = express.Router(); router.get('/m', (req, res) => res.json({})); return router; };
// A function's name can't be written: make.name stays "make".
module.exports.name = () => express.Router();
