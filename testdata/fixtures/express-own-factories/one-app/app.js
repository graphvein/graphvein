const express = require('express');
// One app for every caller: the function does not make it.
const app = express();
module.exports = function get() { return app; };
