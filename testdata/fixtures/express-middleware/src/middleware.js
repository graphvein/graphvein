const auth = require('./auth');
const stamp = require('./stamp');
const effects = require('./effects');

// Members written after the last spread are the module's own.
module.exports = {
  early: stamp,
  ...auth,
  requireKey: auth.requireKey,
  stamp,
  replies: effects,
};
