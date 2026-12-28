import { createBrowserClient } from "@supabase/ssr";
import { createClient, type SupabaseClient } from "@supabase/supabase-js";

let kept: SupabaseClient | null = null;

// The client is built on first use and kept.
export function getClient(): SupabaseClient {
  if (!kept) {
    kept = createBrowserClient("https://fixture.supabase.co", "anon");
  }
  return kept;
}

let given: SupabaseClient | undefined;

// Another caller may give the client, so it is not known which one it is.
export function setGiven(client: SupabaseClient) {
  given = client;
}

export function getGiven() {
  given ??= createClient("https://fixture.supabase.co", "anon");
  return given;
}

export async function viaKept() {
  return getClient().rpc("add", { a: 1, b: 2 });
}

export async function viaGiven() {
  return getGiven().rpc("add", { a: 1, b: 2 });
}
