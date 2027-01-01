// UR-4: the router comes in as a parameter.
const { list } = require("./handlers");

exports.setup = (router, client) => {
  router.get("/setup", list);
  router.put("/setup", list);
  client.get("/setup", list); // UR-D: a parameter with another name
};
