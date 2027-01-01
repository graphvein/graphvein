import { withSentryConfig as sentry } from "@sentry/nextjs";
const config = { basePath: "/shop" };
export default sentry(config, options(), { silent: true });
