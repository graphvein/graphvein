export default function config(phase) {
  return { reactStrictMode: phase === "x" };
}
