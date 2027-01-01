function own(config, options) {
  config.basePath = '/own';
  return config;
}
module.exports = own({ reactStrictMode: true }, { x: 1 });
