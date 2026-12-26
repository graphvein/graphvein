// Called once by the app, and by a test again.
module.exports = function setup(app) { app.use((req, res, next) => { req.id = 1; next(); }); };
