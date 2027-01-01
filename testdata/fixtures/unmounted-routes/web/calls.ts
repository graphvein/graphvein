// The production route is mounted in a way that is not read.
export const orders = () => fetch("/api/orders");
export const user = () => fetch("/api/users/42");
// Another method, and a route that only the test has.
export const add = () => fetch("/api/users/42", { method: "DELETE" });
export const health = () => fetch("/api/health");
