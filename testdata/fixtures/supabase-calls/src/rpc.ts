import type { SupabaseClient } from "@supabase/supabase-js";
import { apiClient, supabase } from "./client";

const ADD = "add";

export async function literal() {
  return supabase.rpc("add", { a: 1, b: 2 });
}

export async function moduleConst() {
  return supabase.rpc(ADD, { a: 1, b: 2 });
}

export async function localConst() {
  const name = "list_notes";
  return supabase.rpc(name, { owner: "u" }).limit(5);
}

export async function get() {
  return supabase.rpc("list_notes", { owner: "u" }, { get: true });
}

export async function head() {
  return supabase.rpc("list_notes", { owner: "u" }, { head: true, count: "exact" });
}

export async function oneOverload() {
  return supabase.rpc("search", { query: "a", max_rows: 5 });
}

export async function otherOverload() {
  return supabase.rpc("search", { query: "a" });
}

export async function maybeUndefined(rows?: number) {
  return supabase.rpc("search", { query: "a", max_rows: rows });
}

export async function sameNames() {
  return supabase.rpc("convert", { value: "1" });
}

export async function wholeBody() {
  return supabase.rpc("track", { event: "open", at: 1 });
}

export async function named() {
  return supabase.rpc("track", { event: "open" });
}

export async function renamed() {
  return supabase.rpc("new_name", { x: 1 });
}

export async function oldName() {
  return supabase.rpc("old_name", { x: 1 });
}

export async function dropped() {
  return supabase.rpc("gone", { x: 1 });
}

export async function fromCode() {
  return supabase.rpc("from_code");
}

export async function mayHaveChanged() {
  return supabase.rpc("may_change", { x: 1 });
}

export async function triggerFunction() {
  return supabase.rpc("touch");
}

export async function unnamedParameters() {
  return supabase.rpc("positional");
}

export async function procedure() {
  return supabase.rpc("cleanup");
}

export async function userType() {
  return supabase.rpc("set_mood", { who: "u", value: "calm" });
}

export async function unqualified() {
  return supabase.rpc("unqualified");
}

export async function otherSchema() {
  return supabase.schema("api").rpc("ping");
}

export async function clientSchema() {
  return apiClient.rpc("to_api", { x: 1 });
}

export async function anySchema(schema: string) {
  return supabase.schema(schema as "api").rpc("ping");
}

export async function anyName(name: string) {
  return supabase.rpc(name);
}

export async function parameter(client: SupabaseClient) {
  return client.rpc("add", { a: 1, b: 2 });
}

export async function missingArgument() {
  return supabase.rpc("two", { a: 1 });
}

export async function unknownArgument() {
  return supabase.rpc("two", { a: 1, b: 2, c: 3 });
}

export async function maybeUnknownArgument(c?: number) {
  return supabase.rpc("two", { a: 1, b: 2, c });
}

export async function builtArguments(args: { a: number; b: number }) {
  return supabase.rpc("two", args);
}

export async function spreadArguments(rest: { b: number }) {
  return supabase.rpc("two", { a: 1, ...rest });
}

export async function parameterInSchema(client: SupabaseClient) {
  return client.schema("api").rpc("ping");
}
