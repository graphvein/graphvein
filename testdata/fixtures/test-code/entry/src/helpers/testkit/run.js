const http = require("http");
http.createServer((req, res) => res.end()).listen(3002);
exports.stop = () => 1;
