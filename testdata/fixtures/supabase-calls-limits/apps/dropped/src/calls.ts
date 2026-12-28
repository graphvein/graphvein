import { createClient } from "@supabase/supabase-js";

const supabase = createClient("https://limits.supabase.co", "anon");

export async function dropped() {
  return supabase.rpc("dropped_by_code");
}

export async function madeAgain() {
  return supabase.rpc("made_again");
}

export async function deletedBucket() {
  return supabase.storage.from("old").list();
}

export async function newBucket() {
  return supabase.storage.from("new").list();
}
