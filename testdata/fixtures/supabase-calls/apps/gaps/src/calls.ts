import { createClient } from "@supabase/supabase-js";

const supabase = createClient("https://gaps.supabase.co", "anon");

export async function known() {
  return supabase.rpc("known");
}

export async function madeByCode() {
  return supabase.rpc("made_a");
}

export async function madeBucket() {
  return supabase.storage.from("made").list();
}
