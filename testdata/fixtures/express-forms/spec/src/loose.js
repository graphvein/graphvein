// Only a test mounts this router: its paths and what runs before them are
// the test's.
const express = require('express');
const router = express.Router();
router.get('/loose', (req, res) => { res.json({ loose: 1 }); });
module.exports = router;
