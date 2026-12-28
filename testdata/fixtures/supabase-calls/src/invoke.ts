import type { SupabaseClient } from "@supabase/supabase-js";
import { supabase } from "./client";

export async function plain() {
  return supabase.functions.invoke("hello", { body: { name: "a" } });
}

export async function typed() {
  const { data } = await supabase.functions.invoke<{ ok: boolean }>("report", { method: "GET", region: "eu-west-1" });
  return data;
}

export async function withPath() {
  return supabase.functions.invoke("stats/daily", { method: "PATCH" });
}

export async function noEntry() {
  return supabase.functions.invoke("missing");
}

export async function anyMethod(method: "GET" | "POST") {
  return supabase.functions.invoke("hello", { method });
}

export async function unknownFunction() {
  return supabase.functions.invoke("absent");
}

export async function withQuery() {
  return supabase.functions.invoke("hello/a?b=1");
}

export async function anyName(name: string) {
  return supabase.functions.invoke(name);
}

export async function parameter(client: SupabaseClient) {
  return client.functions.invoke("hello");
}

export async function disabled() {
  return supabase.functions.invoke("off");
}
