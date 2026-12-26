// A test by the repository's own tests.include.
const app = require('../src/app');
const run = (server) => server;
run(app);
app.use((req, res, next) => { res.status(202); next(); });
