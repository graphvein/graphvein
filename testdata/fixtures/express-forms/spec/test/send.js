module.exports = (app) => ({ get: (path) => app.handle && path });
