import { createClient } from "@supabase/supabase-js";

const supabase = createClient("https://limits.supabase.co", "anon");

export async function kept() {
  await supabase.storage.from("kept").list();
  return supabase.rpc("kept");
}

export async function undone() {
  await supabase.storage.from("undone").list();
  return supabase.rpc("undone");
}

export async function afterIt() {
  return supabase.rpc("after_it");
}
