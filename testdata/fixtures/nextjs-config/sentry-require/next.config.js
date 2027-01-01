const { withSentryConfig } = require("@sentry/nextjs");
module.exports = withSentryConfig({ basePath: "/shop" }, { silent: true });
