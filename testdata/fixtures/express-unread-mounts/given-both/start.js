const { attach } = require("./attach");

exports.start = (app) => {
  attach(app);
  app.listen(3000);
};
