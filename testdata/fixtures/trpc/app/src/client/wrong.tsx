import { api } from "./api";
import { client } from "./vanilla";

const name = "post" as const;

export function Wrong() {
  // @ts-expect-error a mutation is not a query
  api.post.create.useQuery({ title: "x" });
  // @ts-expect-error no such procedure
  api.post.missing.useQuery();
  // @ts-expect-error a router is not a procedure
  api.post.useQuery();
  // The path is computed (status dynamic).
  void client[name].all.query();
  return null;
}
