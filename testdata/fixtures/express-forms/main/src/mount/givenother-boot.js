// Registers middleware on the app another module exports.
const { app } = require('./givenother-app');
module.exports = () => { app.use((req, res, next) => { res.status(202); next(); }); };
