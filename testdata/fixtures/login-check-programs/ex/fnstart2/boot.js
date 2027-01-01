const http = require("http"); module.exports = function (app, port) { const s = http.createServer(app); s.listen(port); };
