const routers = new Map();
exports.add = (name, router) => routers.set(name, router);
exports.start = (app) => routers.forEach((router, name) => app.use("/api", router));
