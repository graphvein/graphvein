(function () {
  var other = require("./o");
  var helpers = {};
  function one() { return other.x(); }
  const two = () => one();
  helpers.three = function () { return two(); };
  module.exports = { one, two };
}());
