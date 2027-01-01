import withPlugin from "some-plugin";
const nextConfig = { basePath: "/shop", reactStrictMode: true };
const options = { enabled: true };
export default withPlugin(withPlugin(nextConfig), options);
