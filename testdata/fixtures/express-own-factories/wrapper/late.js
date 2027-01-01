const express = require('./shared/express');

// Mounted only through lazyUse, a method of the project's own: no path.
module.exports = () => {
  const late = express('late');
  late.get('/late', (req, res) => res.json({}));
  return late;
};
