import { createClient } from "@supabase/supabase-js";

const supabase = createClient("https://none.supabase.co", "anon");

export async function call() {
  await supabase.rpc("add");
  await supabase.functions.invoke("hello");
  return supabase.storage.from("avatars").list();
}
