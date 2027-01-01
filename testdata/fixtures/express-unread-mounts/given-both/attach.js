const gateway = require("some-gateway");

exports.attach = (app) => gateway.add("/admin", app);
