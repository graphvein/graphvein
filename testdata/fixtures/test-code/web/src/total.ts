import { host } from "./host.node";

export const total = async () => (await fetch(`${host}/total`)).json();
if (import.meta.vitest) {
  const { it } = import.meta.vitest;
  it("adds", () => {});
}
