import withPlugin from "some-plugin";
const nextConfig = { basePath: "/shop" };
const wrapped = withPlugin(nextConfig);
export default wrapped;
