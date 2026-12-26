const { app } = require('./givenother-app');
require('./givenother-boot')();
app.get('/c/givenother', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
