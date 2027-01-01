const express = require('express');
const app = express();
app.use('/a', require('./m')());
app.listen(0);
