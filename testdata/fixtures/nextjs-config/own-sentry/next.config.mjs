import { withSentryConfig } from "./sentry.mjs";
export default withSentryConfig({ silent: true }, { basePath: "/shop" });
