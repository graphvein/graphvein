export function h2() {
  console.log("ran h2");
}
export function patch(p) {
  p.commands.find((c) => c.name() === "a").action(h2);
}
