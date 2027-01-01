const tools = require('some-tools');
const config = { reactStrictMode: true };
tools.extend(config, { basePath: '/merged' });
module.exports = config;
