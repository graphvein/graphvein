const http = require("http");

module.exports = function (app, port) {
  const server = http.createServer(app);
  server.listen(port);
};
