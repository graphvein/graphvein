import { createClient } from "@supabase/supabase-js";

const supabase = createClient("https://limits.supabase.co", "anon");

export async function count() {
  return supabase.rpc("count_notes");
}

export async function files() {
  return supabase.storage.from("files").list();
}
