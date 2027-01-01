import { withSentryConfig } from "@sentry/nextjs/config";
const nextConfig = {
  basePath: process.env.NEXT_PUBLIC_BASE_PATH,
  async rewrites() {
    return [{ source: "/status", destination: "/api/health" }];
  },
};
const sentryConfig = withSentryConfig(nextConfig, { silent: true });
export default sentryConfig;
