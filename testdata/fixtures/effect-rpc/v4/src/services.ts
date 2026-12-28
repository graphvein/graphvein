import { Effect } from "effect";

export const loadUser = (id: string) => Effect.succeed({ id });
export function writeFile(path: string) {
  return Effect.succeed(path.length);
}
