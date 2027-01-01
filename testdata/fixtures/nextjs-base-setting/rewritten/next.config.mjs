export default {
  basePath: process.env.NEXT_PUBLIC_BASE_PATH,
  async rewrites() {
    return { beforeFiles: [{ source: "/api/health", destination: "https://status.example.com/health" }] };
  },
};
