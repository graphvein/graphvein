export function h2() {
  console.log("ran h2");
}
export function registerPlugins(y) {
  y.command("a", "a", () => {}, h2);
}
