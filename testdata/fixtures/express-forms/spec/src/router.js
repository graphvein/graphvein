const express = require('express');
const router = express.Router();
router.get('/routed', (req, res) => { res.json({ routed: 1 }); });
router.param('id', (req, res, next) => { next(); });
router.get('/with/:id', (req, res) => { res.status(201).json({ id: req.params.id }); });
module.exports = router;
