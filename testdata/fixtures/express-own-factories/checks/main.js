const express = require('express');
const app = express();
app.mount = (path, load) => app.use(path, load());
app.mount('/v1', require('./create'));
app.listen(3000);
