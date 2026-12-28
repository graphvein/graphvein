import { createClient } from "@supabase/supabase-js";

const supabase = createClient("https://several.supabase.co", "anon");

export async function one() {
  return supabase.functions.invoke("one");
}
