const express = require('express');
const oj = express.response.json;
express.response.json = function (b) { return oj.call(this, { w: b }); };
