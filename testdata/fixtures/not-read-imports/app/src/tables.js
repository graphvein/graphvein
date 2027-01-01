// FN-I1: require calls, also inside a function.
const knex = require("knex");

module.exports.open = () => knex({ client: "pg" });
module.exports.later = () => {
  const { Queue } = require("bullmq");
  return new Queue("mail");
};
