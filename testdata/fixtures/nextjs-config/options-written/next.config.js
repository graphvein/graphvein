const plugin = require('some-plugin');
const options = { dest: 'public' };
options.basePath = '/z';
module.exports = plugin({ images: {} }, options);
