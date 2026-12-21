const { PHASE_DEVELOPMENT_SERVER } = require('next/constants');

// A phase function: every branch builds the config from object literals
// and spreads of the local object.
module.exports = async phase => {
  let nextConfig = {
    reactStrictMode: true,
    images: {
      unoptimized: true,
    },
  };
  if (phase === PHASE_DEVELOPMENT_SERVER) {
    nextConfig = { ...nextConfig, distDir: '.next-dev' };
  } else {
    nextConfig = { ...nextConfig, poweredByHeader: false };
  }
  return nextConfig;
};
