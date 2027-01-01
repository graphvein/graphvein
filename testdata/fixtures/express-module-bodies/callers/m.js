const h = require("./helpers");
function go() { return h.one() + h.two(); }
// The same name twice: the outer one is not the inner one's module.
(function () {
  const h = require("./o");
  function inner() { return h.x(); }
}());
