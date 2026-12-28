import { createClient } from "@supabase/supabase-js";

const supabase = createClient("https://limits.supabase.co", "anon");

export async function first() {
  return supabase.rpc("first");
}

export async function bucket() {
  return supabase.storage.from("files").list();
}
