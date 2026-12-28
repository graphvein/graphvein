export function listUsers() {
  return "users";
}
export function guarded(guard: () => unknown) {
  return typeof guard;
}
export function never() {
  return "never runs";
}
export function audited() {
  return "audited";
}
